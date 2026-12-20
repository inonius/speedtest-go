package results

import (
	"bytes"
	"errors"
	"image/png"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/image/font"

	"github.com/librespeed/speedtest/config"
	"github.com/librespeed/speedtest/database"
	"github.com/librespeed/speedtest/database/memory"
	"github.com/librespeed/speedtest/database/schema"
)

const sessionUUID = "0193e0a1-1111-7222-8333-444455556666"

type fakeSessions struct {
	calls []string
	err   error
}

func (f *fakeSessions) Fetch(uuid, ipVersion string) (schema.SessionInfo, error) {
	f.calls = append(f.calls, uuid+" "+ipVersion)
	if f.err != nil {
		return schema.SessionInfo{}, f.err
	}
	dl, ul := 0.0, 0.614
	return schema.SessionInfo{DownloadLoss: &dl, UploadLoss: &ul, ISP: "AS64496 Example Network"}, nil
}

func drawResult(t *testing.T, id, ispInfo, extra string) (image []byte, height int) {
	t.Helper()
	if err := database.DB.Insert(&schema.TelemetryData{UUID: id, ISPInfo: ispInfo, Extra: extra, Download: "1.00", Upload: "1.00", Ping: "1.00", Jitter: "1.00"}); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	DrawPNG(w, httptest.NewRequest("GET", "/results/?id="+id, nil))
	if w.Code != 200 {
		t.Fatalf("%s: status = %d", id, w.Code)
	}
	b := w.Body.Bytes()
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return b, img.Bounds().Dy()
}

func TestDrawPNG(t *testing.T) {
	Initialize(&config.Config{})
	database.DB = memory.Open("")
	browser := `{"server":"s","extra":{"type_name":"ipv6","speedtest_session_uuid":"` + sessionUUID + `"}}`

	// ブラウザの結果 (ISP情報が空文字列) も，CLIの結果 ({}) も画像にできる
	for id, isp := range map[string]string{"a": `{"processedString":"","rawIspInfo":""}`, "b": `{}`, "c": `{"processedString":"x - ISP (1 km)","rawIspInfo":{"ip":"192.0.2.1"}}`} {
		if _, h := drawResult(t, id, isp, browser); h != canvasHeight {
			t.Errorf("height = %d", h)
		}
	}

	fake := &fakeSessions{}
	sessionDB = fake
	defer func() { sessionDB = nil }()
	withLoss, h := drawResult(t, "d", `{}`, browser)
	if h != canvasHeight+packetLossHeight {
		t.Errorf("height = %d", h)
	}
	if len(fake.calls) != 1 || fake.calls[0] != sessionUUID+" ipv6" {
		t.Errorf("calls = %v", fake.calls)
	}

	// 分からない場合も画像は出す
	for id, extra := range map[string]string{"e": `{"server":"s"}`, "f": ``, "g": `{"extra":"text"}`, "h": `{"extra":{"type_name":"ipv6","speedtest_session_uuid":"x"}}`} {
		if b, _ := drawResult(t, id, `{}`, extra); bytes.Equal(b, withLoss) {
			t.Errorf("%s: must not show the packet loss", id)
		}
	}
	if len(fake.calls) != 1 {
		t.Errorf("calls = %v", fake.calls)
	}
	fake.err = errors.New("down")
	drawResult(t, "i", `{}`, browser)
}

func TestFormatPacketLoss(t *testing.T) {
	zero := 0.0
	if got := formatPacketLoss(&zero); got != "0.00 %" {
		t.Error(got)
	}
	if got := formatPacketLoss(nil); got != "-" {
		t.Error(got)
	}
}

func TestFitText(t *testing.T) {
	Initialize(&config.Config{})
	d := &font.Drawer{Face: ispFace}
	if got := fitText(d, "ISP: AS64496 Example", 484); got != "ISP: AS64496 Example" {
		t.Error(got)
	}
	got := fitText(d, "ISP: "+strings.Repeat("Long Network ", 20), 484)
	if w := d.MeasureString(got).Round(); !strings.HasSuffix(got, "...") || w > 484 || w < 440 {
		t.Errorf("%q: width %d", got, w)
	}
}

func TestJST(t *testing.T) {
	utc := time.Date(2026, 12, 20, 15, 30, 0, 0, time.UTC)
	if got := utc.In(jst).Format("2006-01-02 15:04:05 MST"); got != "2026-12-21 00:30:00 JST" {
		t.Error(got)
	}
}
