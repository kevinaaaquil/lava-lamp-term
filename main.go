package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/pem"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"golang.org/x/crypto/ssh"
)

// --- Styles ---

var (
	subtle    = lipgloss.AdaptiveColor{Light: "#D9DCCF", Dark: "#383838"}
	highlight = lipgloss.AdaptiveColor{Light: "#874BFD", Dark: "#7D56F4"}
	special   = lipgloss.AdaptiveColor{Light: "#43BF6D", Dark: "#73F59F"}
	errColor  = lipgloss.AdaptiveColor{Light: "#FF5F87", Dark: "#FF5F87"}

	baseStyle = lipgloss.NewStyle().
			BorderStyle(lipgloss.NormalBorder()).
			BorderForeground(subtle).
			Padding(1, 2)

	titleStyle = lipgloss.NewStyle().
			Foreground(highlight).
			Bold(true).
			MarginBottom(1)

	countStyle = lipgloss.NewStyle().
			Foreground(special).
			Bold(true).
			Align(lipgloss.Center).
			Width(20).
			Height(3).
			Padding(1)
)

// --- Model ---

type state int

const (
	stateCountdown state = iota
	stateCapturing
	stateGenerating
	stateResult
	stateError
)

type model struct {
	state      state
	countdown  int
	privateKey string
	publicKey  string
	errorMsg   string
	entropy    []byte
	width      int
	height     int
	devMode    bool
	imagePath  string
}

func initialModel(devMode bool, imagePath string) model {
	m := model{
		state:     stateCountdown,
		countdown: 3,
		devMode:   devMode,
		imagePath: imagePath,
	}
	if imagePath != "" {
		m.state = stateCapturing
	}
	return m
}

// --- Messages ---

type tickMsg time.Time
type captureMsg []byte
type errMsg error
type keyGenMsg struct {
	priv string
	pub  string
}

// --- Commands ---

func tickCmd() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func loadImageCmd(path string) tea.Cmd {
	return func() tea.Msg {
		data, err := os.ReadFile(path)
		if err != nil {
			return errMsg(fmt.Errorf("Failed to read image %s: %w", path, err))
		}
		if len(data) == 0 {
			return errMsg(fmt.Errorf("Image file is empty: %s", path))
		}
		return captureMsg(data)
	}
}

func captureImageCmd(devMode bool) tea.Cmd {
	return func() tea.Msg {
		var tmpFile string
		if devMode {
			b := make([]byte, 8)
			if _, err := rand.Read(b); err != nil {
				return errMsg(fmt.Errorf("Failed to generate dev filename: %v", err))
			}
			tmpFile = filepath.Join("/tmp", hex.EncodeToString(b)+"_ssh_random_image.jpg")
			// In dev mode we keep the file; no defer os.Remove
		} else {
			tmpFile = "lava_lamp_capture.jpg"
			defer os.Remove(tmpFile)
		}

		var cmd *exec.Cmd
		switch runtime.GOOS {
		case "darwin":
			// Try imagesnap (often installed via brew)
			// If not available, we could try screencapture (but that's screen, not camera)
			// Using ffmpeg is another option: ffmpeg -f avfoundation -i "0" -frames:v 1 capture.jpg
			// But since we can't assume tools, we check path first.

			// We'll try a few known commands
			if _, err := exec.LookPath("imagesnap"); err == nil {
				cmd = exec.Command("imagesnap", "-w", "1", tmpFile)
			} else if _, err := exec.LookPath("ffmpeg"); err == nil {
				// Attempt to capture from default device
				cmd = exec.Command("ffmpeg", "-f", "avfoundation", "-framerate", "30", "-i", "0", "-frames:v", "1", "-y", tmpFile)
			} else {
				return errMsg(fmt.Errorf("No camera tool found (imagesnap or ffmpeg required on macOS)"))
			}
		case "linux":
			if _, err := exec.LookPath("fswebcam"); err == nil {
				cmd = exec.Command("fswebcam", "-r", "640x480", "--no-banner", tmpFile)
			} else if _, err := exec.LookPath("ffmpeg"); err == nil {
				cmd = exec.Command("ffmpeg", "-f", "video4linux2", "-i", "/dev/video0", "-vframes", "1", "-y", tmpFile)
			} else {
				return errMsg(fmt.Errorf("No camera tool found (fswebcam or ffmpeg required on Linux)"))
			}
		default:
			return errMsg(fmt.Errorf("Unsupported OS: %s", runtime.GOOS))
		}

		// Run the command
		if output, err := cmd.CombinedOutput(); err != nil {
			return errMsg(fmt.Errorf("Capture failed: %v\nOutput: %s", err, output))
		}

		// Read the file
		data, err := os.ReadFile(tmpFile)
		if err != nil {
			return errMsg(fmt.Errorf("Failed to read capture: %v", err))
		}

		return captureMsg(data)
	}
}

// Custom reader that expands entropy using SHA256 to create an infinite stream
type entropyReader struct {
	seed    []byte
	counter uint64
	buffer  []byte
}

func (r *entropyReader) Read(p []byte) (n int, err error) {
	totalRead := 0
	for totalRead < len(p) {
		if len(r.buffer) == 0 {
			// Refill buffer using Hash(seed + counter)
			h := sha256.New()
			h.Write(r.seed)
			// Very simple counter implementation
			cntBytes := make([]byte, 8)
			for i := 0; i < 8; i++ {
				cntBytes[i] = byte(r.counter >> (i * 8))
			}
			h.Write(cntBytes)
			r.buffer = h.Sum(nil)
			r.counter++
		}

		nCopy := copy(p[totalRead:], r.buffer)
		totalRead += nCopy
		r.buffer = r.buffer[nCopy:]
	}
	return totalRead, nil
}

func generateKeysCmd(entropy []byte) tea.Cmd {
	return func() tea.Msg {
		// Hash the image first to get a concentrated seed
		seedSum := sha256.Sum256(entropy)
		// Use the seed directly for Ed25519 (32 bytes)
		// Ed25519 keys are deterministic from a seed.
		// We use NewKeyFromSeed to ensure it's derived directly from the "lava lamp" entropy.
		pub, priv, err := ed25519.GenerateKey(nil) // Or use NewKeyFromSeed(seedSum[:])
		// To truly act as a random generator using the image as entropy, we should probably
		// use the entropyReader. However, NewKeyFromSeed makes it deterministic for the image.
		// Let's use NewKeyFromSeed so the same image produces the same key (feature, not bug).
		_ = seedSum
		// Actually, let's stick to using the reader for randomness if we want it to be "unpredictable"
		// beyond just the image, or stick to deterministic if we want "image = key".
		// The original code used a reader. Let's use NewKeyFromSeed for simplicity and robustness.
		pub, priv, err = ed25519.GenerateKey(&entropyReader{seed: seedSum[:]})
		if err != nil {
			return errMsg(fmt.Errorf("Key generation failed: %v", err))
		}

		// Encode Private Key (OpenSSH format)
		// We use the ssh package to marshal into OpenSSH private key format
		pemBlock, err := ssh.MarshalPrivateKey(priv, "")
		if err != nil {
			return errMsg(fmt.Errorf("Private key marshalling failed: %v", err))
		}
		privPEM := pem.EncodeToMemory(pemBlock)

		// Encode Public Key (Authorized Key format)
		sshPub, err := ssh.NewPublicKey(pub)
		if err != nil {
			return errMsg(fmt.Errorf("Public key conversion failed: %v", err))
		}
		pubBytes := ssh.MarshalAuthorizedKey(sshPub)

		return keyGenMsg{priv: string(privPEM), pub: string(pubBytes)}
	}
}

func (m model) Init() tea.Cmd {
	if m.imagePath != "" {
		return loadImageCmd(m.imagePath)
	}
	return tickCmd()
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c", "esc":
			return m, tea.Quit
		case "r":
			if m.imagePath != "" {
				m.state = stateCapturing
				return m, loadImageCmd(m.imagePath)
			}
			m.state = stateCountdown
			m.countdown = 3
			return m, tickCmd()
		}

	case tickMsg:
		if m.state == stateCountdown {
			m.countdown--
			if m.countdown <= 0 {
				m.state = stateCapturing
				return m, captureImageCmd(m.devMode)
			}
			return m, tickCmd()
		}

	case captureMsg:
		m.state = stateGenerating
		m.entropy = []byte(msg)
		return m, generateKeysCmd(m.entropy)

	case keyGenMsg:
		m.state = stateResult
		m.privateKey = msg.priv
		m.publicKey = msg.pub
		return m, nil

	case errMsg:
		m.state = stateError
		m.errorMsg = msg.Error()
		return m, nil

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
	}

	return m, nil
}

// --- View ---

func (m model) View() string {
	var content string

	switch m.state {
	case stateCountdown:
		content = fmt.Sprintf("\n\n%s\n\nSnapshot in %d...", countStyle.Render(fmt.Sprintf("%d", m.countdown)), m.countdown)
	case stateCapturing:
		if m.imagePath != "" {
			content = titleStyle.Render("📂 Loading image...")
		} else {
			content = titleStyle.Render("📸 Say Cheese! Capturing...")
		}
	case stateGenerating:
		content = titleStyle.Render("⚙️  Processing Entropy & Generating Keys...")
	case stateResult:
		pubView := lipgloss.NewStyle().Foreground(lipgloss.Color("86")).Render(m.publicKey)
		privView := lipgloss.NewStyle().Foreground(lipgloss.Color("204")).Render(m.privateKey)

		content = fmt.Sprintf(
			"%s\n\n%s\n%s\n\n%s\n%s",
			titleStyle.Render("✨ Ed25519 Keys Generated from Chaos! ✨"),
			lipgloss.NewStyle().Bold(true).Render("Public Key (authorized_keys):"),
			pubView,
			lipgloss.NewStyle().Bold(true).Render("Private Key (OpenSSH Format):"),
			privView,
		)
	case stateError:
		content = fmt.Sprintf(
			"%s\n\n%s\n\n%s",
			titleStyle.Render("⚠️  Camera Error"),
			lipgloss.NewStyle().Foreground(errColor).Render(m.errorMsg),
			"Please ensure 'imagesnap' (macOS) or 'fswebcam' (Linux) is installed.\nOr simply ensure your webcam is accessible.",
		)
	}

	return baseStyle.Render(content) + "\n\n(press q to quit, r to rerun)"
}

func main() {
	dev := flag.Bool("dev", false, "store captured image in /tmp with a uuid_ssh_random_image filename")
	imagePath := flag.String("image", "", "path to image file to use as entropy instead of webcam")
	flag.Parse()

	p := tea.NewProgram(initialModel(*dev, *imagePath))
	if _, err := p.Run(); err != nil {
		fmt.Printf("Alas, there's been an error: %v", err)
		os.Exit(1)
	}
}
