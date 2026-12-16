package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
)

// Read the user's own installed Rex glyphs. Only the monochrome masks are
// cached and transferable. No application artwork ships with the executable.
func cacheArtwork() {
	if runtime.GOOS != "darwin" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e", asset("assets/rex-icons.jxa")).Output()
	var masks map[string][]byte
	if err == nil && json.Unmarshal(raw, &masks) == nil && len(masks) > 0 {
		_ = saveJSON(filepath.Join(rootDir(), "icons.json"), masks)
	}
}

func pigment(name string, x, y float64, dim bool) color.NRGBA {
	c := brand[name]
	if dim {
		c = muted
	}
	r, g, b := c.RGB()
	pixels := [3]float64{float64(r), float64(g), float64(b)}
	if name == "agy" && !dim {
		for _, p := range [][7]float64{{8, 15, 5, 17, 0, 185, 92}, {31, 13, 5, 17, 252, 65, 61}, {20, 2, 4, 14, 255, 228, 50}} {
			a := min(1.0, max(0.0, (p[3]-math.Hypot(x-p[0], y-p[1]))/(p[3]-p[2])))
			for k, v := range pixels {
				pixels[k] = math.Round(v + (p[4+k]-v)*a)
			}
		}
	}
	return color.NRGBA{uint8(pixels[0]), uint8(pixels[1]), uint8(pixels[2]), 255}
}
func logoPNG(kind string, mask []byte, dim bool) string {
	if len(mask) != 1600 || kind == "?" || icons[kind] == "" {
		return ""
	}
	img := image.NewNRGBA(image.Rect(0, 0, 40, 40))
	for i, alpha := range mask {
		if alpha == 0 {
			continue
		}
		x, y := i%40, i/40
		c := pigment(kind, float64(x)+0.5, float64(y)+0.5, dim)
		c.A = alpha
		img.SetNRGBA(x, y, c)
	}
	var b bytes.Buffer
	if png.Encode(&b, img) != nil {
		return ""
	}
	return base64.StdEncoding.EncodeToString(b.Bytes())
}

type logo struct {
	id   int
	png  string
	sent bool
}
type artwork struct {
	logos     map[string]*logo
	positions strings.Builder
	last      string
}

func loadArtwork() *artwork {
	if os.Getenv("REX_BLOCK") == "" || os.Getenv("TMUX") != "" || os.Getenv("NO_COLOR") != "" {
		return nil
	}
	var masks map[string][]byte
	if readJSON(filepath.Join(rootDir(), "icons.json"), &masks) != nil {
		return nil
	}
	a := &artwork{logos: map[string]*logo{}}
	id := 1 + rand.IntN(1<<30)
	for name, mask := range masks {
		for _, dim := range []bool{false, true} {
			if png := logoPNG(name, mask, dim); png != "" {
				id++
				a.logos[fmt.Sprint(name, dim)] = &logo{id: id, png: png}
			}
		}
	}
	return a
}
func (a *artwork) place(kind string, x, y int, dim bool) bool {
	if a == nil {
		return false
	}
	l := a.logos[fmt.Sprint(kind, dim)]
	if l == nil {
		return false
	}
	fmt.Fprintf(&a.positions, "\x1b[%d;%dH\x1b_Gq=2,a=p,i=%d,p=%d,c=2,r=1,C=1,z=1\x1b\\", y+1, x+1, l.id, y*65536+x+1)
	return true
}
func (a *artwork) render(clear bool) string {
	var out strings.Builder
	next := a.positions.String()
	a.positions.Reset()
	if clear {
		next = ""
	}
	if a.last == "" && next == "" && !clear {
		return ""
	}
	out.WriteString("\x1b7")
	for _, l := range a.logos {
		if l.sent && (clear || next != a.last) {
			mode := "i"
			if clear {
				mode = "I"
			}
			fmt.Fprintf(&out, "\x1b_Gq=2,a=d,d=%s,i=%d\x1b\\", mode, l.id)
		}
		if clear || l.sent || !strings.Contains(next, fmt.Sprintf("i=%d,", l.id)) {
			continue
		}
		for rest := l.png; len(rest) > 0; {
			n := min(4000, len(rest))
			prefix := ""
			if rest == l.png {
				prefix = fmt.Sprintf("a=t,f=100,i=%d,", l.id)
			}
			more := 0
			if n < len(rest) {
				more = 1
			}
			fmt.Fprintf(&out, "\x1b_Gq=2,%sm=%d;%s\x1b\\", prefix, more, rest[:n])
			rest = rest[n:]
		}
		l.sent = true
	}
	out.WriteString(next)
	out.WriteString("\x1b8")
	a.last = next
	return out.String()
}
func (a *artwork) paint(screen tcell.Screen) {
	screen.Show()
	fmt.Fprint(os.Stdout, a.render(false))
}
