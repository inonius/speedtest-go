package results

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"regexp"

	"github.com/golang/freetype"
	log "github.com/sirupsen/logrus"
	"golang.org/x/image/font"

	"github.com/librespeed/speedtest/config"
	"github.com/librespeed/speedtest/database"
	"github.com/librespeed/speedtest/database/mysql"
	"github.com/librespeed/speedtest/database/schema"
)

// inonius: 結果の画像に，v3backendが持つパケロス率とISPの名前を載せる

var sessionUUIDPattern = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

type sessionFetcher interface {
	Fetch(sessionUUID, ipVersion string) (schema.SessionInfo, error)
}

// 画面の見出しと同じ色
var (
	colorIPv4 = image.NewUniform(color.RGBA{255, 102, 0, 255})
	colorIPv6 = image.NewUniform(color.RGBA{0, 102, 0, 255})
)

// nilなら画像に載せない
var sessionDB sessionFetcher

func initSessions(conf *config.Config) {
	if conf.SessionsTable == "" {
		return
	}
	if conf.DatabaseType != "mysql" {
		log.Fatal("sessions_table requires database_type=\"mysql\"")
	}
	db, err := mysql.OpenSessions(conf.DatabaseHostname, conf.DatabaseUsername, conf.DatabasePassword, conf.DatabaseName, conf.SessionsTable)
	if err != nil {
		log.Fatalf("Cannot open sessions table: %s", err)
	}
	sessionDB = db
}

// parseSession は，計測結果と一緒に送られたセッションのuuidとIPバージョンを取り出す
func parseSession(telemetryExtra string) (sessionUUID, ipVersion string, ok bool) {
	var extra struct {
		Extra struct {
			TypeName    string `json:"type_name"`
			SessionUUID string `json:"speedtest_session_uuid"`
		} `json:"extra"`
	}
	// 古いクライアントの結果には入っていない
	if err := json.Unmarshal([]byte(telemetryExtra), &extra); err != nil || !sessionUUIDPattern.MatchString(extra.Extra.SessionUUID) {
		return "", "", false
	}
	return extra.Extra.SessionUUID, extra.Extra.TypeName, true
}

// fetchSession は，分からない項目を空にして返す
func fetchSession(telemetryExtra string) schema.SessionInfo {
	uuid, ipVersion, ok := parseSession(telemetryExtra)
	if !ok {
		return schema.SessionInfo{}
	}
	info, err := sessionDB.Fetch(uuid, ipVersion)
	if err != nil {
		log.Errorf("Error fetching session: %s", err)
	}
	return info
}

// fetchOtherResult は，同じセッションで計測した，もう一方のIPバージョンの結果を返す．無ければnil
func fetchOtherResult(record *schema.TelemetryData, session schema.SessionInfo) *schema.TelemetryData {
	uuid, ipVersion, ok := parseSession(record.Extra)
	if !ok || session.IPv4ID == "" || session.IPv6ID == "" {
		return nil
	}
	own, otherID, otherVersion := session.IPv4ID, session.IPv6ID, "ipv6"
	if ipVersion == "ipv6" {
		own, otherID, otherVersion = session.IPv6ID, session.IPv4ID, "ipv4"
	}
	if own != record.UUID {
		return nil
	}
	other, err := database.DB.FetchByUUID(otherID)
	if err != nil {
		log.Errorf("Error fetching the other result of the session: %s", err)
		return nil
	}
	// 同じセッションの結果であることを確かめる
	if u, v, ok := parseSession(other.Extra); !ok || u != uuid || v != otherVersion {
		return nil
	}
	return other
}

func formatPacketLoss(v *float64) string {
	if v == nil {
		return "-"
	}
	return fmt.Sprintf("%.2f %%", *v)
}

// drawPacketLoss は "Packet Loss 0.31 %" を中央揃えで描く
func drawPacketLoss(drawer *font.Drawer, centerX, y int, v *float64, valueColor image.Image) {
	drawer.Face = ispFace
	label, value := "Packet Loss  ", formatPacketLoss(v)
	x := centerX - drawer.MeasureString(label+value).Round()/2
	drawer.Dot = freetype.Pt(x, y)
	drawer.Src = colorMeasure
	drawer.DrawString(label)
	drawer.Src = valueColor
	drawer.DrawString(value)
}

// fitText は，幅に収まらない文字列の末尾を省略する
func fitText(drawer *font.Drawer, text string, maxWidth int) string {
	if drawer.MeasureString(text).Round() <= maxWidth {
		return text
	}
	r := []rune(text)
	for len(r) > 0 && drawer.MeasureString(string(r)+"...").Round() > maxWidth {
		r = r[:len(r)-1]
	}
	return string(r) + "..."
}

// combineResults は，IPv4とIPv6の結果を，計測した順に縦に並べて1枚にする
func combineResults(images [2]*image.RGBA, versions [2]string) *image.RGBA {
	const titleHeight = 34
	footerHeight := images[0].Bounds().Dy() - footerTop(images[0].Bounds().Dy())
	bodyHeight := images[0].Bounds().Dy() - footerHeight
	canvas := image.NewRGBA(image.Rect(0, 0, canvasWidth, 2*(titleHeight+bodyHeight)+footerHeight))
	draw.Draw(canvas, canvas.Bounds(), image.White, image.Point{}, draw.Src)

	y := 0
	for i, img := range images {
		title, titleColor := "IPv4", colorIPv4
		if versions[i] == "ipv6" {
			title, titleColor = "IPv6", colorIPv6
		}
		if i > 0 {
			draw.Draw(canvas, image.Rect(0, y, canvasWidth, y+1), colorSeparator, image.Point{}, draw.Src)
		}
		drawer := &font.Drawer{Dst: canvas, Face: upDownLabelFace, Src: titleColor}
		drawer.Dot = freetype.Pt((canvasWidth-drawer.MeasureString(title).Round())/2, y+titleHeight-4)
		drawer.DrawString(title)
		y += titleHeight

		// 時刻の欄は，最後の結果の分だけ残す
		height := bodyHeight
		if i == len(images)-1 {
			height += footerHeight
		}
		draw.Draw(canvas, image.Rect(0, y, canvasWidth, y+height), img, image.Point{}, draw.Src)
		y += height
	}
	return canvas
}
