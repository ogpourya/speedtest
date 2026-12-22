package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

const (
	defaultServer = "https://speedtest.pishgaman.net"
	dlPath        = "/downloading"
	upPath        = "/upload"
	testDuration  = 12 * time.Second
	uploadSize    = 30 * 1024 * 1024
	gaugeW        = 29
	gaugeH        = 10
)

var (
	serverFlag   = flag.String("server", defaultServer, "speed test server URL")
	downloadFlag = flag.Bool("dl", false, "only test download")
	uploadFlag   = flag.Bool("up", false, "only test upload")
	singleFlag   = flag.Bool("single", false, "single connection mode")
	threadsFlag  = flag.Int("threads", 6, "number of concurrent connections")

	testCancel context.CancelFunc
)

var (
	accentSty = lipgloss.NewStyle().Foreground(lipgloss.Color("#2EF8BB"))
	dimSty    = lipgloss.NewStyle().Foreground(lipgloss.Color("#8B949E"))
	boldSty   = lipgloss.NewStyle().Bold(true)
	labelSty  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#2EF8BB"))
	errSty    = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF6B6B"))
	unitSty   = lipgloss.NewStyle().Foreground(lipgloss.Color("#9AA4B2"))
	needleSty = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF7B72")).Bold(true)
	baseSty   = lipgloss.NewStyle().Padding(1, 2)
)

func main() {
	flag.Parse()

	server := *serverFlag
	doDL := *downloadFlag || (!*downloadFlag && !*uploadFlag)
	doUP := *uploadFlag || (!*downloadFlag && !*uploadFlag)
	threads := *threadsFlag
	if *singleFlag {
		threads = 1
	}
	if threads < 1 {
		threads = 1
	}

	p := tea.NewProgram(initialModel(server, doDL, doUP, threads))
	if _, err := p.Run(); err != nil {
		log.Fatal(err)
	}
}

type phase int

const (
	phaseDownload phase = iota
	phaseUpload
	phaseDone
)

type model struct {
	server  string
	doDL    bool
	doUP    bool
	threads int

	phase phase

	dlLive *int64
	upLive *int64
	dlDone bool
	upDone bool
	dlTime time.Time
	upTime time.Time

	dlResult float64
	upResult float64
	dlErr    error
	upErr    error

	dlPeak float64
	upPeak float64

	ready bool
}

type tickMsg time.Time

func initialModel(server string, doDL, doUP bool, threads int) model {
	m := model{
		server:  server,
		doDL:    doDL,
		doUP:    doUP,
		threads: threads,
		phase:   phaseDownload,
		dlLive:  new(int64),
		upLive:  new(int64),
		dlTime:  time.Now(),
		upTime:  time.Now(),
	}

	if !doDL && doUP {
		m.phase = phaseUpload
	}

	return m
}

func (m model) Init() tea.Cmd {
	ctx, cancel := context.WithCancel(context.Background())
	testCancel = cancel

	cmds := []tea.Cmd{tickEvery(200 * time.Millisecond)}

	if m.doDL {
		cmds = append(cmds, runDownloadCmd(ctx, m.server, m.dlLive, testDuration, m.threads))
	} else if m.doUP {
		cmds = append(cmds, runUploadCmd(ctx, m.server, m.upLive, testDuration, m.threads))
	}

	return tea.Batch(cmds...)
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.ready = true

	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			if testCancel != nil {
				testCancel()
			}
			return m, tea.Quit
		}

	case tickMsg:
		if !m.dlDone && m.doDL {
			speed := speedMbps(atomic.LoadInt64(m.dlLive), time.Since(m.dlTime))
			if speed > m.dlPeak {
				m.dlPeak = speed
			}
		}
		if !m.upDone && m.doUP {
			speed := speedMbps(atomic.LoadInt64(m.upLive), time.Since(m.upTime))
			if speed > m.upPeak {
				m.upPeak = speed
			}
		}
		return m, tickEvery(200 * time.Millisecond)

	case dlDoneMsg:
		m.dlResult = msg.speed
		m.dlErr = msg.err
		m.dlDone = true
		if msg.speed > m.dlPeak {
			m.dlPeak = msg.speed
		}

		if m.doUP {
			m.phase = phaseUpload
			m.upTime = time.Now()
			ctx, cancel := context.WithCancel(context.Background())
			testCancel = cancel
			return m, tea.Batch(
				runUploadCmd(ctx, m.server, m.upLive, testDuration, m.threads),
				tickEvery(200*time.Millisecond),
			)
		}
		m.phase = phaseDone
		return m, tea.Quit

	case upDoneMsg:
		m.upResult = msg.speed
		m.upErr = msg.err
		m.upDone = true
		if msg.speed > m.upPeak {
			m.upPeak = msg.speed
		}
		m.phase = phaseDone
		return m, tea.Quit
	}

	return m, nil
}

type dlDoneMsg struct {
	speed float64
	err   error
}
type upDoneMsg struct {
	speed float64
	err   error
}

func (m model) View() string {
	if !m.ready {
		return ""
	}

	var blocks []string

	if m.doDL {
		if m.phase == phaseDownload || !m.doUP {
			var spd float64
			if m.dlDone {
				spd = m.dlResult
			} else {
				spd = speedMbps(atomic.LoadInt64(m.dlLive), time.Since(m.dlTime))
			}
			blocks = append(blocks, renderGauge("Download", spd, m.dlPeak, m.dlErr))
		} else {
			blocks = append(blocks, compactLine("Download", m.dlResult, m.dlPeak, m.dlErr))
		}
	}

	if m.doUP && (m.phase == phaseUpload || m.phase == phaseDone || !m.doDL) {
		var spd float64
		if m.upDone {
			spd = m.upResult
		} else {
			spd = speedMbps(atomic.LoadInt64(m.upLive), time.Since(m.upTime))
		}
		blocks = append(blocks, renderGauge("Upload", spd, m.upPeak, m.upErr))
	}

	content := lipgloss.JoinVertical(lipgloss.Left, blocks...)

	if m.phase != phaseDone {
		content += "\n" + dimSty.Render("q: quit")
	}

	return baseSty.Render(content)
}

func compactLine(name string, speed, peak float64, testErr error) string {
	if testErr != nil {
		return fmt.Sprintf("%s %s",
			labelSty.Render(fmt.Sprintf("%-8s", name)),
			errSty.Render(fmt.Sprintf("error (%v)", testErr)),
		)
	}

	line := fmt.Sprintf("%s %s%s",
		labelSty.Render(fmt.Sprintf("%-8s", name)),
		boldSty.Render(fmt.Sprintf("%.1f", speed)),
		unitSty.Render(fmtSpeed(speed, true)),
	)
	if peak > 0 {
		line += dimSty.Render(" peak ") +
			boldSty.Render(fmt.Sprintf("%.1f", peak)) +
			unitSty.Render(fmtSpeed(peak, true))
	}
	return line
}

func speedFrac(speed, maxMbps float64) float64 {
	return min(max(speed/maxMbps, 0), 1)
}

func gaugeScale(maxMbps float64) float64 {
	ladder := []float64{10, 25, 50, 100, 250, 500, 1000, 2500, 5000, 10000}
	for _, lim := range ladder {
		if maxMbps <= lim {
			return lim
		}
	}
	scale := 10000.0
	for scale < maxMbps {
		scale *= 2.5
	}
	return scale
}

type gaugeCell struct {
	bits  byte
	level uint8
}

var brailleBits = [2][4]byte{
	{0x01, 0x02, 0x04, 0x40},
	{0x08, 0x10, 0x20, 0x80},
}

type brailleCanvas struct {
	w, h  int
	cells []gaugeCell
}

func newBrailleCanvas(w, h int) *brailleCanvas {
	return &brailleCanvas{w: w, h: h, cells: make([]gaugeCell, w*h)}
}

func (c *brailleCanvas) set(px, py int, level uint8) {
	pw, ph := c.w*2, c.h*4
	if px < 0 || px >= pw || py < 0 || py >= ph {
		return
	}
	cell := &c.cells[(py/4)*c.w+px/2]
	cell.bits |= brailleBits[px%2][py%4]
	if level > cell.level {
		cell.level = level
	}
}

func (c *brailleCanvas) line(x0, y0, x1, y1 int, level uint8) {
	dx, dy := abs(x1-x0), abs(y1-y0)
	sx, sy := 1, 1
	if x0 > x1 {
		sx = -1
	}
	if y0 > y1 {
		sy = -1
	}
	err := dx - dy
	for {
		c.set(x0, y0, level)
		if x0 == x1 && y0 == y1 {
			return
		}
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x0 += sx
		}
		if e2 < dx {
			err += dx
			y0 += sy
		}
	}
}

func (c *brailleCanvas) dot(cx, cy, r int, level uint8) {
	for y := -r; y <= r; y++ {
		for x := -r; x <= r; x++ {
			if x*x+y*y <= r*r {
				c.set(cx+x, cy+y, level)
			}
		}
	}
}

func (c *brailleCanvas) render() []string {
	styles := [4]lipgloss.Style{
		lipgloss.NewStyle(),
		dimSty,
		accentSty,
		needleSty,
	}
	rows := make([]string, c.h)
	for y := range c.h {
		var b strings.Builder
		runLevel := uint8(255)
		var run strings.Builder
		flush := func() {
			if run.Len() > 0 {
				b.WriteString(styles[runLevel].Render(run.String()))
				run.Reset()
			}
		}
		for x := range c.w {
			cell := c.cells[y*c.w+x]
			if cell.level != runLevel {
				flush()
				runLevel = cell.level
			}
			if cell.bits == 0 {
				run.WriteByte(' ')
			} else {
				run.WriteRune(rune(0x2800) + rune(cell.bits))
			}
		}
		flush()
		rows[y] = strings.TrimRight(b.String(), " ")
	}
	return rows
}

func dialPoint(f float64, r float64) (float64, float64) {
	deg := 210 - 240*f
	rad := deg * math.Pi / 180
	return math.Cos(rad) * r, -math.Sin(rad) * r
}

func renderDial(speed, maxMbps float64) []string {
	c := newBrailleCanvas(gaugeW, gaugeH)
	pw, ph := gaugeW*2, gaugeH*4
	cx, cy := pw/2, ph-14
	r := 24.0

	frac := speedFrac(speed, maxMbps)

	for i := 0; i <= 240; i++ {
		f := float64(i) / 240
		level := uint8(1)
		if f <= frac {
			level = 2
		}
		for _, dr := range []float64{-1, 0, 1} {
			dx, dy := dialPoint(f, r+dr)
			x, y := cx+int(math.Round(dx)), cy+int(math.Round(dy))
			c.set(x, y, level)
		}
	}

	for i := 0; i <= 20; i++ {
		f := float64(i) / 20
		length := 2
		if i%5 == 0 {
			length = 5
		}
		dx, dy := dialPoint(f, r-2)
		ex, ey := dialPoint(f, r-2-float64(length))
		c.line(cx+int(math.Round(dx)), cy+int(math.Round(dy)),
			cx+int(math.Round(ex)), cy+int(math.Round(ey)), 1)
	}

	ndx, ndy := dialPoint(frac, r-4)
	theta := (210 - 240*frac) * math.Pi / 180
	for _, da := range []float64{-0.06, -0.03, 0, 0.03, 0.06} {
		rad := theta + da
		hx, hy := math.Cos(rad)*3, -math.Sin(rad)*3
		c.line(cx+int(math.Round(hx)), cy+int(math.Round(hy)),
			cx+int(math.Round(ndx*math.Cos(da)-ndy*math.Sin(da))),
			cy+int(math.Round(ndx*math.Sin(da)+ndy*math.Cos(da))), 3)
	}
	c.dot(cx, cy, 2, 3)

	return c.render()
}

func renderGauge(name string, speed, peak float64, testErr error) string {
	if testErr != nil {
		return fmt.Sprintf("%s %s",
			labelSty.Render(name),
			errSty.Render(fmt.Sprintf("error (%v)", testErr)),
		)
	}

	maxMbps := gaugeScale(max(speed, peak))
	rows := renderDial(speed, maxMbps)
	header := lipgloss.NewStyle().Width(gaugeW).Align(lipgloss.Center).
		Render(labelSty.Render(name))

	right := fmt.Sprintf("%.0f", maxMbps)
	scale := dimSty.Render("    0" + strings.Repeat(" ", gaugeW-4-len(right)-5) + right)

	readout := boldSty.Render(fmt.Sprintf("%.1f", speed)) + unitSty.Render(fmtSpeed(speed, true))
	if peak > 0 {
		readout += dimSty.Render("  peak ") +
			boldSty.Render(fmt.Sprintf("%.1f", peak)) +
			unitSty.Render(fmtSpeed(peak, true))
	}
	footer := lipgloss.NewStyle().Width(gaugeW).Align(lipgloss.Center).Render(readout)

	rows = append([]string{header}, rows...)
	rows = append(rows, scale, footer)
	return strings.Join(rows, "\n")
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func runDownloadCmd(ctx context.Context, server string, live *int64, dur time.Duration, threads int) tea.Cmd {
	return func() tea.Msg {
		tr := &http.Transport{
			MaxIdleConnsPerHost: threads,
			MaxConnsPerHost:     threads,
		}
		client := &http.Client{Transport: tr}
		defer client.CloseIdleConnections()

		var wg sync.WaitGroup
		done := make(chan struct{})

		for range threads {
			wg.Add(1)
			go func() {
				defer wg.Done()
				buf := make([]byte, 64*1024)
				for {
					select {
					case <-done:
						return
					case <-ctx.Done():
						return
					default:
					}
					req, err := http.NewRequest("GET", server+dlPath, nil)
					if err != nil {
						return
					}
					q := req.URL.Query()
					q.Set("n", fmt.Sprintf("%d", time.Now().UnixNano()))
					req.URL.RawQuery = q.Encode()

					resp, err := client.Do(req)
					if err != nil {
						continue
					}
					for {
						n, err := resp.Body.Read(buf)
						if n > 0 {
							atomic.AddInt64(live, int64(n))
						}
						if err != nil {
							break
						}
					}
					resp.Body.Close()
				}
			}()
		}

		select {
		case <-ctx.Done():
			close(done)
			wg.Wait()
			return dlDoneMsg{err: ctx.Err()}
		case <-time.After(dur):
			close(done)
			wg.Wait()
		}

		total := atomic.LoadInt64(live)
		if total == 0 {
			return dlDoneMsg{err: fmt.Errorf("no data received")}
		}
		return dlDoneMsg{speed: speedMbps(total, dur)}
	}
}

func runUploadCmd(ctx context.Context, server string, live *int64, dur time.Duration, threads int) tea.Cmd {
	return func() tea.Msg {
		data := make([]byte, uploadSize)
		if _, err := rand.Read(data); err != nil {
			return upDoneMsg{err: fmt.Errorf("failed to generate data: %w", err)}
		}

		tr := &http.Transport{
			MaxIdleConnsPerHost: threads,
			MaxConnsPerHost:     threads,
		}
		client := &http.Client{Transport: tr}
		defer client.CloseIdleConnections()

		var wg sync.WaitGroup
		done := make(chan struct{})

		for range threads {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for {
					select {
					case <-done:
						return
					case <-ctx.Done():
						return
					default:
					}
					body := &countingReader{r: bytes.NewReader(data), total: live}
					req, err := http.NewRequest("POST", server+upPath, body)
					if err != nil {
						continue
					}
					q := req.URL.Query()
					q.Set("n", fmt.Sprintf("%d", time.Now().UnixNano()))
					req.URL.RawQuery = q.Encode()
					req.Header.Set("Content-Type", "application/octet-stream")
					req.ContentLength = int64(len(data))

					resp, err := client.Do(req)
					if err != nil {
						continue
					}
					io.Copy(io.Discard, resp.Body)
					resp.Body.Close()
				}
			}()
		}

		select {
		case <-ctx.Done():
			close(done)
			wg.Wait()
			return upDoneMsg{err: ctx.Err()}
		case <-time.After(dur):
			close(done)
			wg.Wait()
		}

		total := atomic.LoadInt64(live)
		if total == 0 {
			return upDoneMsg{err: fmt.Errorf("no data sent")}
		}
		return upDoneMsg{speed: speedMbps(total, dur)}
	}
}

type countingReader struct {
	r     io.Reader
	total *int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if n > 0 {
		atomic.AddInt64(c.total, int64(n))
	}
	return n, err
}

func tickEvery(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func speedMbps(total int64, elapsed time.Duration) float64 {
	s := elapsed.Seconds()
	if s <= 0 {
		return 0
	}
	return float64(total) * 8 / s / 1_000_000
}

func fmtSpeed(mbps float64, short bool) string {
	if mbps >= 1000 {
		if short {
			return " Gbps"
		}
		return fmt.Sprintf("%.2f Gbps", mbps/1000)
	}
	if short {
		return " Mbps"
	}
	return fmt.Sprintf("%.2f Mbps", mbps)
}
