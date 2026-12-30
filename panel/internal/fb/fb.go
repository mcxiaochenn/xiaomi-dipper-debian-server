package fb

import (
	"fmt"
	"image"
	"os"
	"strconv"
	"strings"
	"syscall"
)

const (
	fbDevPath  = "/dev/fb0"
	ttyDevPath = "/dev/tty1"
	fbBlank    = "/sys/class/graphics/fb0/blank"
	blPath     = "/sys/class/backlight/ae94000.dsi.0/brightness"

	kdSetMode  = 0x4B3A
	kdText     = 0x00
	kdGraphics = 0x01
)

// Screen manages /dev/fb0 output, TTY graphics mode, blanking, and backlight.
type Screen struct {
	Width  int
	Height int
	Stride int
	fbFile *os.File
	ttyFd  int
	rawBuf []byte
}

// Open opens /dev/fb0, reads geometry/stride from sysfs, and switches tty1 to KD_GRAPHICS.
func Open() (*Screen, error) {
	w, h := 1080, 2248
	if raw, err := os.ReadFile("/sys/class/graphics/fb0/virtual_size"); err == nil {
		parts := strings.Split(strings.TrimSpace(string(raw)), ",")
		if len(parts) == 2 {
			if pw, err1 := strconv.Atoi(parts[0]); err1 == nil && pw > 0 {
				w = pw
			}
			if ph, err2 := strconv.Atoi(parts[1]); err2 == nil && ph > 0 {
				h = ph
			}
		}
	}

	stride := w * 4
	if raw, err := os.ReadFile("/sys/class/graphics/fb0/stride"); err == nil {
		if ps, err := strconv.Atoi(strings.TrimSpace(string(raw))); err == nil && ps >= w*4 {
			stride = ps
		}
	}

	f, err := os.OpenFile(fbDevPath, os.O_RDWR, 0)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", fbDevPath, err)
	}

	ttyFd := -1
	if tf, err := os.OpenFile(ttyDevPath, os.O_RDWR, 0); err == nil {
		ttyFd = int(tf.Fd())
		// Switch tty1 to graphics mode so kernel fbcon/cursor never overwrites our framebuffer.
		_, _, _ = syscall.Syscall(syscall.SYS_IOCTL, uintptr(ttyFd), kdSetMode, kdGraphics)
		// Keep fd open until Close()
		_ = tf
	}

	return &Screen{
		Width:  w,
		Height: h,
		Stride: stride,
		fbFile: f,
		ttyFd:  ttyFd,
		rawBuf: make([]byte, stride*h),
	}, nil
}

// Close restores tty1 to KD_TEXT and closes /dev/fb0.
func (s *Screen) Close() {
	if s.ttyFd >= 0 {
		_, _, _ = syscall.Syscall(syscall.SYS_IOCTL, uintptr(s.ttyFd), kdSetMode, kdText)
		_ = syscall.Close(s.ttyFd)
		s.ttyFd = -1
	}
	if s.fbFile != nil {
		_ = s.fbFile.Close()
		s.fbFile = nil
	}
}

// Flush converts an RGBA image to BGRX with hardware stride alignment and writes it to /dev/fb0.
func (s *Screen) Flush(img *image.RGBA) error {
	if s.fbFile == nil {
		return nil
	}
	b := img.Bounds()
	w := b.Dx()
	if w > s.Width {
		w = s.Width
	}
	h := b.Dy()
	if h > s.Height {
		h = s.Height
	}

	src := img.Pix
	srcStride := img.Stride
	dst := s.rawBuf
	dstStride := s.Stride

	for y := 0; y < h; y++ {
		sRow := y * srcStride
		dRow := y * dstStride
		for x := 0; x < w; x++ {
			si := sRow + x*4
			di := dRow + x*4
			// Xiaomi Mi 8 msmdrmfb pixel layout: R(16,8) G(8,8) B(0,8) -> BGRX little-endian
			dst[di+0] = src[si+2] // B
			dst[di+1] = src[si+1] // G
			dst[di+2] = src[si+0] // R
			dst[di+3] = 0xFF
		}
	}

	_, err := s.fbFile.WriteAt(dst, 0)
	return err
}

// SetBlank blanks (off) or unblanks (on) the AMOLED panel.
func (s *Screen) SetBlank(on bool, brightness int) {
	val := "4\n"
	if on {
		val = "0\n"
	}
	_ = os.WriteFile(fbBlank, []byte(val), 0644)
	if on {
		s.SetBrightness(brightness)
	}
}

// SetBrightness sets panel backlight brightness (0..1023).
func (s *Screen) SetBrightness(val int) {
	if val < 10 {
		val = 10
	}
	if val > 1023 {
		val = 1023
	}
	_ = os.WriteFile(blPath, []byte(strconv.Itoa(val)+"\n"), 0644)
}
