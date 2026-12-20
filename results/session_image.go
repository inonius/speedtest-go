package results

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/golang/freetype/truetype"
	log "github.com/sirupsen/logrus"
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"

	"github.com/librespeed/speedtest/database/schema"
)

// inonius: 結果の画像．SNSなどで共有しやすい大きさ (1200x630) で，見る人の環境によらず暗い背景にする

const (
	imageWidth, imageHeight = 1200, 630
	imageMargin             = 48
	cardTop, cardHeight     = 112, 448
	cardGap                 = 24
	cardPadding             = 32
)

//go:embed images/inonius-logo.png
var logoBytes []byte

// 画面のダークモードと同じ色
var (
	colorBackground = rgb(0x242933)
	colorCard       = rgb(0x2e3440)
	colorLine       = rgb(0x434c5e)
	colorText       = rgb(0xe5e9f0)
	colorMuted      = rgb(0xa3adbf)
	colorDown       = rgb(0x8c9eff)
	colorUp         = rgb(0x4cc36a)
	colorIPv4       = rgb(0xff8a3d)
	colorIPv6       = rgb(0x4cc36a)
)

// 画像の時刻は日本時間で表示する
var jst = time.FixedZone("JST", 9*60*60)

func rgb(v uint32) *image.Uniform {
	return image.NewUniform(color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255})
}

type cardData struct {
	record  *schema.TelemetryData
	session schema.SessionInfo
	version string // "ipv4", "ipv6"
}

func newCard(record *schema.TelemetryData, session schema.SessionInfo) cardData {
	_, version, ok := parseSession(record.Extra)
	if !ok {
		version = "ipv4"
		if strings.Contains(record.IPAddress, ":") {
			version = "ipv6"
		}
	}
	if session.ISP == "" {
		// 読めなくても，ISPの欄を空けるだけでよい
		var result Result
		if err := json.Unmarshal([]byte(record.ISPInfo), &result); err == nil {
			session.ISP = result.RawISPInfo.Organization
		}
	}
	return cardData{record, session, version}
}

// drawSessionPNG は計測結果の画像を返す．IPv4とIPv6の両方を計測したセッションなら，どちらのIDでも両方を載せる
func drawSessionPNG(w http.ResponseWriter, record *schema.TelemetryData) {
	session := fetchSession(record.Extra)
	cards := []cardData{newCard(record, session)}
	if other := fetchOtherResult(record, session); other != nil {
		cards = append(cards, newCard(other, fetchSession(other.Extra)))
		// 計測した順に並べる．IDは時刻順に並ぶ (ULID)
		if cards[1].record.UUID < cards[0].record.UUID {
			cards[0], cards[1] = cards[1], cards[0]
		}
	}

	w.Header().Set("Content-Disposition", "inline; filename="+record.UUID+".png")
	w.Header().Set("Content-Type", "image/png")
	if err := png.Encode(w, drawCards(cards)); err != nil {
		log.Errorf("Failed to output image to HTTP client: %s", err)
	}
}

func drawCards(cards []cardData) *image.RGBA {
	p := painter{image.NewRGBA(image.Rect(0, 0, imageWidth, imageHeight)), map[faceKey]font.Face{}}
	draw.Draw(p.img, p.img.Bounds(), colorBackground, image.Point{}, draw.Src)

	if logo, err := png.Decode(bytes.NewReader(logoBytes)); err == nil {
		draw.Draw(p.img, logo.Bounds().Add(image.Pt(imageMargin-8, 22)), logo, image.Point{}, draw.Over)
	}
	p.text("iNonius Speed Test", imageMargin+76, 74, 42, bold, colorText)
	p.textRight("inonius.net", imageWidth-imageMargin, 74, 36, bold, colorDown)

	width := (imageWidth - 2*imageMargin - cardGap*(len(cards)-1)) / len(cards)
	for i, c := range cards {
		p.card(c, imageMargin+i*(width+cardGap), width)
	}

	last := cards[len(cards)-1].record.Timestamp
	p.text(last.In(jst).Format("2006-01-02 15:04:05 MST"), imageMargin, 604, 24, light, colorMuted)
	p.textRight("Powered by LibreSpeed", imageWidth-imageMargin, 604, 24, light, colorMuted)
	return p.img
}

func (p painter) card(c cardData, left, width int) {
	p.roundedRect(image.Rect(left, cardTop, left+width, cardTop+cardHeight), 16, colorCard)
	x, inner := left+cardPadding, width-2*cardPadding

	title, titleColor := "IPv4", colorIPv4
	if c.version == "ipv6" {
		title, titleColor = "IPv6", colorIPv6
	}
	p.text(title, x, cardTop+54, 42, bold, titleColor)
	p.text(p.fit(c.session.ISP, inner, 26, light), x, cardTop+94, 26, light, colorMuted)

	for i, v := range []struct {
		label, speed string
		loss         *float64
		color        image.Image
	}{
		{"Download", c.record.Download, c.session.DownloadLoss, colorDown},
		{"Upload", c.record.Upload, c.session.UploadLoss, colorUp},
	} {
		x := x + i*inner/2
		// 速い回線では桁が増えるので，単位は上に置く
		end := p.text(v.label, x, cardTop+152, 30, bold, colorText)
		p.text("Mbps", end+10, cardTop+152, 24, light, colorMuted)
		p.text(formatSpeed(v.speed), x, cardTop+226, 76, light, v.color)
		end = p.text("Packet Loss", x, cardTop+276, 24, light, colorMuted)
		p.text(formatPacketLoss(v.loss), end+10, cardTop+276, 26, bold, colorText)
	}

	draw.Draw(p.img, image.Rect(x, cardTop+312, x+inner, cardTop+314), colorLine, image.Point{}, draw.Src)

	hops := "-"
	if c.session.Hops != nil {
		hops = strconv.Itoa(*c.session.Hops)
	}
	for _, v := range []struct {
		label, value, unit string
		column             int // 幅に対する%
	}{
		{"RTT", formatMs(c.record.Ping), "ms", 0}, {"Jitter", formatMs(c.record.Jitter), "ms", 42}, {"Hops", hops, "", 82},
	} {
		x := x + v.column*inner/100
		p.text(v.label, x, cardTop+358, 26, light, colorMuted)
		end := p.text(v.value, x, cardTop+408, 42, light, colorText)
		if v.value != "-" {
			p.text(v.unit, end+8, cardTop+408, 26, light, colorMuted)
		}
	}
}

// formatSpeed は，大きい値を整数にする (画面と同じ)
func formatSpeed(s string) string {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return "-"
	}
	if v < 10 {
		return fmt.Sprintf("%.2f", v)
	}
	return fmt.Sprintf("%.0f", v)
}

func formatMs(s string) string {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return "-"
	}
	if v >= 100 {
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf("%.2f", v)
}

func formatPacketLoss(v *float64) string {
	if v == nil {
		return "-"
	}
	return fmt.Sprintf("%.2f %%", *v)
}

type weight int

const (
	light weight = iota
	bold
)

type faceKey struct {
	size   int
	weight weight
}

// painter のfacesは使い回すためのもの．font.Faceは同時に使えないので，画像ごとに作る
type painter struct {
	img   *image.RGBA
	faces map[faceKey]font.Face
}

func (p painter) face(size int, w weight) font.Face {
	k := faceKey{size, w}
	if p.faces[k] == nil {
		f := fontLight
		if w == bold {
			f = fontBold
		}
		p.faces[k] = truetype.NewFace(f, &truetype.Options{Size: float64(size), DPI: 72})
	}
	return p.faces[k]
}

// text は左端と下端 (ベースライン) の位置に描き，右端の位置を返す
func (p painter) text(s string, x, y, size int, w weight, c image.Image) int {
	d := font.Drawer{Dst: p.img, Src: c, Face: p.face(size, w), Dot: fixed.P(x, y)}
	d.DrawString(s)
	return d.Dot.X.Ceil()
}

func (p painter) textRight(s string, right, y, size int, w weight, c image.Image) {
	p.text(s, right-font.MeasureString(p.face(size, w), s).Ceil(), y, size, w, c)
}

// fit は，幅に収まらない文字列の末尾を省略する
func (p painter) fit(s string, maxWidth, size int, w weight) string {
	face := p.face(size, w)
	if font.MeasureString(face, s).Ceil() <= maxWidth {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && font.MeasureString(face, string(r)+"...").Ceil() > maxWidth {
		r = r[:len(r)-1]
	}
	return strings.TrimRight(string(r), " ") + "..."
}

func (p painter) roundedRect(r image.Rectangle, radius float32, c image.Image) {
	w, h := float32(r.Dx()), float32(r.Dy())
	z := vector.NewRasterizer(r.Dx(), r.Dy())
	z.MoveTo(radius, 0)
	z.LineTo(w-radius, 0)
	z.QuadTo(w, 0, w, radius)
	z.LineTo(w, h-radius)
	z.QuadTo(w, h, w-radius, h)
	z.LineTo(radius, h)
	z.QuadTo(0, h, 0, h-radius)
	z.LineTo(0, radius)
	z.QuadTo(0, 0, radius, 0)
	z.ClosePath()
	z.Draw(p.img, r, c, image.Point{})
}
