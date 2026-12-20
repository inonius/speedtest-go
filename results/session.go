package results

import (
	"encoding/json"
	"fmt"
	"image"
	"regexp"

	"github.com/golang/freetype"
	log "github.com/sirupsen/logrus"
	"golang.org/x/image/font"

	"github.com/librespeed/speedtest/config"
	"github.com/librespeed/speedtest/database/mysql"
	"github.com/librespeed/speedtest/database/schema"
)

// inonius: 結果の画像に，v3backendが持つパケロス率とISPの名前を載せる

var sessionUUIDPattern = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

type sessionFetcher interface {
	Fetch(sessionUUID, ipVersion string) (schema.SessionInfo, error)
}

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

// fetchSession は，計測結果と一緒に送られたセッションのuuidから調べる．分からない項目は空
func fetchSession(telemetryExtra string) schema.SessionInfo {
	var extra struct {
		Extra struct {
			TypeName    string `json:"type_name"`
			SessionUUID string `json:"speedtest_session_uuid"`
		} `json:"extra"`
	}
	// 古いクライアントの結果には入っていない
	if err := json.Unmarshal([]byte(telemetryExtra), &extra); err != nil || !sessionUUIDPattern.MatchString(extra.Extra.SessionUUID) {
		return schema.SessionInfo{}
	}
	info, err := sessionDB.Fetch(extra.Extra.SessionUUID, extra.Extra.TypeName)
	if err != nil {
		log.Errorf("Error fetching session: %s", err)
	}
	return info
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
