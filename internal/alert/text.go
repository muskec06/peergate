package alert

import (
	"cmp"
	"fmt"
	"strings"
	"time"
	_ "time/tzdata" // servers may come without it
	"unicode"

	"github.com/muskec06/peergate/internal/health"
)

// As in the console.
var zone = func() *time.Location {
	z, err := time.LoadLocation("Europe/Istanbul")
	if err != nil {
		panic(err) // it is embedded
	}
	return z
}()

// maxListed is how many problems of a kind a message names.
const maxListed = 20

type texts struct {
	opened, closed, reminded, more string // with a number
	test, testBody                 string
	openedTitle, closedTitle       string
	remindedTitle, footer          string
	severity                       map[health.Severity]string
	problems                       map[string]string
}

var languages = map[string]texts{
	"tr": {
		opened: "%d yeni sorun", closed: "%d sorun çözüldü", reminded: "%d kritik sorun hâlâ açık", more: "… ve %d sorun daha",
		test: "Deneme iletisi", testBody: "Uyarılar çalışıyor. Yapmanız gereken bir şey yok.",
		openedTitle: "Yeni sorunlar", closedTitle: "Çözülenler", remindedTitle: "Hâlâ açık olanlar",
		footer:   "Ayrıntılar konsolun “Sorunlar” sayfasında. peergate kendiliğinden hiçbir şeyi değiştirmez; yedek sunucuya geçişe siz karar verirsiniz.",
		severity: map[health.Severity]string{health.Critical: "Kritik", health.Warning: "Uyarı"},
		problems: map[string]string{
			"netbird_unreadable":    "NetBird sunucusundan bilgi alınamıyor. Sunucunun çalıştığını denetleyin.",
			"site_down":             "Sahaya erişilemiyor, hiçbir ağ geçidi bağlı değil. Oradaki elektriği ve internet bağlantısını denetleyin.",
			"site_degraded":         "Ağ geçitlerinden biri bağlı değil; saha diğeri üzerinden çalışıyor.",
			"device_missing":        "Normalde hep bağlı olan bu cihaz çevrimdışı.",
			"disk_low":              "Diskte az yer kaldı. Dolmadan yer açın.",
			"relay_down":            "Aktarma sunucusu yanıt vermiyor. Doğrudan bağlanamayan cihazlar birbirine erişemez.",
			"alert_failed":          "Bu kanaldan uyarı gönderilemiyor. Ayarlarını denetleyin.",
			"unreadable":            "Yedeklerin durumu okunamıyor.",
			"not_active":            "Bu sunucu şu an hizmette değil.",
			"backup_none":           "Hiç yedek yok. Yedek zamanlayıcısını kurun.",
			"backup_old":            "En yeni yedek 13 saatten eski. Zamanlayıcının çalıştığını denetleyin.",
			"backup_failed":         "Son yedekleme başarısız oldu.",
			"backup_shrunk":         "En yeni yedek, bir öncekinin yarısından küçük. NetBird'de veri kaybolmadığını denetleyin.",
			"standby_none":          "Yedek sunucu kurulmamış.",
			"standby_never_came":    "Yedek sunucu henüz hiç yedek almaya gelmedi. Oradaki zamanlayıcıyı kurun.",
			"standby_late":          "Yedek sunucu 3 saattir yedek almaya gelmiyor. Çalıştığını denetleyin.",
			"standby_copy_old":      "Yedek sunucu en yeni yedeği almamış. Oradaki günlüğe bakın.",
			"standby_unreachable":   "Yedek sunucu yanıt vermiyor.",
			"standby_relay_down":    "Yedek sunucunun aktarma sunucusu yanıt vermiyor. Ana sunucu giderse doğrudan bağlanamayan cihazlar birbirine erişemez.",
			"cert_missing":          "Sunucu kendi alan adında yanıt vermiyor.",
			"cert_invalid":          "Sunucunun sertifikası geçerli değil. Hemen yenileyin.",
			"cert_expiring":         "Sunucunun sertifikası 14 gün içinde bitiyor. Yenileyin.",
			"standby_cert_invalid":  "Yedek sunucunun sertifikası geçerli değil. Devralırsa cihazlar bağlanamaz.",
			"standby_cert_expiring": "Yedek sunucunun sertifikası 14 gün içinde bitiyor. Yenileyin.",
		},
	},
	"en": {
		opened: "new problems: %d", closed: "solved: %d", reminded: "critical and still open: %d", more: "… and %d more",
		test: "Test message", testBody: "Alerts work. There is nothing you have to do.",
		openedTitle: "New problems", closedTitle: "Solved", remindedTitle: "Still open",
		footer:   "The page “Problems” of the console has the details. peergate changes nothing by itself; you decide about a failover.",
		severity: map[health.Severity]string{health.Critical: "Critical", health.Warning: "Warning"},
		problems: map[string]string{
			"netbird_unreadable":    "The NetBird server cannot be read. Check that it runs.",
			"site_down":             "The site cannot be reached, no gateway is connected. Check its power and its internet connection.",
			"site_degraded":         "One of the gateways is not connected; the site works through another one.",
			"device_missing":        "This device is offline, but usually always connected.",
			"disk_low":              "There is little space left on the disk. Free some before it is full.",
			"relay_down":            "The relay does not answer. Devices that cannot connect directly do not reach each other.",
			"alert_failed":          "Alerts cannot be sent this way. Check its settings.",
			"unreadable":            "The state of the backups cannot be read.",
			"not_active":            "This server is not in service.",
			"backup_none":           "There is no backup. Set up the timer for backups.",
			"backup_old":            "The newest backup is older than 13 hours. Check that the timer runs.",
			"backup_failed":         "The last backup failed.",
			"backup_shrunk":         "The newest backup is less than half the size of the one before. Check that no data was lost in NetBird.",
			"standby_none":          "There is no standby.",
			"standby_never_came":    "The standby has never come for backups. Set up its timer.",
			"standby_late":          "The standby has not come for backups for 3 hours. Check that it runs.",
			"standby_copy_old":      "The standby has not copied the newest backup. See the log there.",
			"standby_unreachable":   "The standby does not answer.",
			"standby_relay_down":    "The relay of the standby does not answer. If the primary is lost, devices that cannot connect directly do not reach each other.",
			"cert_missing":          "The server does not answer at its domain.",
			"cert_invalid":          "The certificate of the server is not valid. Renew it now.",
			"cert_expiring":         "The certificate of the server ends within 14 days. Renew it.",
			"standby_cert_invalid":  "The certificate of the standby is not valid. Devices could not connect if it took over.",
			"standby_cert_expiring": "The certificate of the standby ends within 14 days. Renew it.",
		},
	},
}

// write returns the subject and the text of a message.
func (t texts) write(label string, m Message) (subject, text string) {
	var parts []string
	var out strings.Builder
	list := func(count, title string, problems []health.Problem) {
		if len(problems) == 0 {
			return
		}
		parts = append(parts, fmt.Sprintf(count, len(problems)))
		fmt.Fprintf(&out, "%s:\n", title)
		for i, p := range problems {
			if i == maxListed {
				fmt.Fprintf(&out, t.more+"\n", len(problems)-i)
				break
			}
			fmt.Fprintf(&out, "- [%s] ", t.severity[p.Severity])
			if name := clean(p.Name); name != "" {
				out.WriteString(name + ": ")
			}
			// The end of a problem needs no advice.
			what := cmp.Or(t.problems[p.Code], p.Code)
			if p.Closed != nil {
				what, _, _ = strings.Cut(what, ". ")
			}
			out.WriteString(what + " (" + p.Since.In(zone).Format("2006-01-02 15:04"))
			if p.Closed != nil {
				out.WriteString(" – " + p.Closed.In(zone).Format("2006-01-02 15:04"))
			}
			out.WriteString(")\n")
		}
		out.WriteString("\n")
	}
	list(t.opened, t.openedTitle, m.Opened)
	list(t.reminded, t.remindedTitle, m.Reminded)
	list(t.closed, t.closedTitle, m.Closed)
	if m.Test {
		parts = append(parts, t.test)
		out.WriteString(t.testBody + "\n\n")
	}
	out.WriteString(t.footer + "\n")
	return "peergate" + strings.TrimRight(" "+label, " ") + ": " + strings.Join(parts, ", "), out.String()
}

// clean makes one short line of a name, which comes from NetBird and may be
// chosen by the owner of a device.
func clean(name string) string {
	name = strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return ' '
		}
		return r
	}, name)
	if r := []rune(name); len(r) > 80 {
		name = string(r[:79]) + "…"
	}
	return strings.Join(strings.Fields(name), " ")
}
