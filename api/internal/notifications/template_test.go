package notifications

import (
	"strings"
	"testing"

	"github.com/malarscouterna/scoutrustning/api/internal/db"
)

func TestItemListsNameArticlesWithoutProductName(t *testing.T) {
	for _, tracked := range []bool{true, false} {
		d := BookingEmailData{Lang: "sv", Items: []db.ListBookingItemsRow{
			{CommonName: "Såg", LocationName: "Förrådet", IndividuallyTracked: tracked},
			{CommonName: "Yxa", LocationName: "Förrådet", IndividuallyTracked: tracked},
		}}

		html := buildItemsHTML(d.Lang, d.Items)
		// One card per article, each headed by its own name.
		if got := strings.Count(html, ">1 st<"); got != 2 {
			t.Errorf("tracked=%v: want two cards of one item in html, got %d: %s", tracked, got, html)
		}
		for _, name := range []string{"Såg", "Yxa"} {
			if !strings.Contains(html, ">"+name+"<span") {
				t.Errorf("tracked=%v: no card headed %q: %s", tracked, name, html)
			}
		}

		for channel, body := range map[string]string{
			"- ": buildBookingText(d, "", "", "", "", ""),
			"• ": BookingDetailText(d),
		} {
			for _, name := range []string{"Såg", "Yxa"} {
				if !strings.Contains(body, channel+name+"\n") {
					t.Errorf("tracked=%v: want line %q in: %s", tracked, channel+name, body)
				}
			}
		}
	}
}
