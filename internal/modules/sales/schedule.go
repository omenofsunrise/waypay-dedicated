package sales

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"
	"waypay_dedicated/sdk"

	"waypay_dedicated/internal/modules/people"
)

const maxAmount int64 = 999999999999

type item = sdk.PriceItem
type terms struct {
	Total   int64  `json:"total"`
	Initial int64  `json:"initial"`
	Signed  string `json:"signed"`
	First   string `json:"first"`
	Months  int    `json:"months"`
}
type line struct {
	Num    int    `json:"num"`
	Due    string `json:"due"`
	Amount int64  `json:"amount"`
}
type plan struct {
	Lines []line `json:"lines"`
}
type sale struct {
	Received      *bool           `json:"initial_received,omitempty"`
	Investor      string          `json:"investor_id"`
	InitialMethod string          `json:"initial_method,omitempty"`
	Quote         string          `json:"quote,omitempty"`
	Extra         sdk.ExtraFields `json:"extra,omitempty"`
	Client        string          `json:"client_id"`

	Items      []item            `json:"items"`
	New        []people.Identity `json:"new_guarantors"`
	Guarantors []string          `json:"guarantors"`
	terms
	plan
}

func day(s string) time.Time { t, _ := time.Parse(time.DateOnly, s); return t }
func today() string          { return time.Now().UTC().Add(3 * time.Hour).Format(time.DateOnly) }
func (s *sale) validate() (int64, error) {
	if !uuid(s.Client) || len(s.Items) < 1 || len(s.Items) > 100 || len(s.Guarantors)+len(s.New) > 20 {
		return 0, errors.New("Укажите клиента и товары")
	}
	if day(s.Signed).Year() < 1900 || s.Signed > today() || day(s.First).IsZero() || s.First <= s.Signed || day(s.First).Year() > 9900 {
		return 0, errors.New("Дата рассрочки не может быть позже сегодня, первый платёж должен быть позже даты рассрочки")
	}
	seen := map[string]bool{}
	for _, id := range s.Guarantors {
		if !uuid(id) || seen[id] {
			return 0, errors.New("Проверьте поручителей")
		}
		seen[id] = true
	}
	for i := range s.New {
		if err := s.New[i].Normalize(); err != nil {
			return 0, err
		}
		phone := s.New[i].Phone
		if seen[phone] {
			return 0, errors.New("У поручителей совпадают телефоны")
		}
		seen[phone] = true
	}
	var cost int64
	s.Total = 0
	for i := range s.Items {
		v := &s.Items[i]
		v.Name = strings.TrimSpace(v.Name)
		if v.Name == "" || v.Quantity < 1 || v.Quantity > 100000 || v.Buy < 1 || v.Sell < 1 || v.Buy > (maxAmount-cost)/v.Quantity || v.Sell > (maxAmount-s.Total)/v.Quantity {
			return 0, errors.New("Проверьте товар, количество и цены")
		}
		cost += v.Buy * v.Quantity
		s.Total += v.Sell * v.Quantity
	}
	if s.Months < 1 || s.Months > 120 || s.Initial < 0 || s.Initial > s.Total-int64(s.Months) {
		return 0, errors.New("Проверьте первоночальный взнос и срок от 1 до 120 месяцев")
	}
	return cost, nil
}
func (t terms) standard() plan {
	var p plan
	if t.Initial > 0 {
		p.Lines = append(p.Lines, line{0, t.Signed, t.Initial})
	}
	first := day(t.First)
	left, n := t.Total-t.Initial, int64(t.Months)
	for i := 1; i <= t.Months; i++ {
		last := time.Date(first.Year(), first.Month()+time.Month(i), 0, 0, 0, 0, 0, time.UTC)
		due := last.AddDate(0, 0, min(first.Day(), last.Day())-last.Day())
		amount := left / n
		if int64(i) <= left%n {
			amount++
		}
		p.Lines = append(p.Lines, line{i, due.Format(time.DateOnly), amount})
	}
	return p
}
func (t terms) checked(raw json.RawMessage) (plan, error) {
	var wire struct {
		Lines []struct {
			Num    *int   `json:"num"`
			Due    string `json:"due"`
			Amount int64  `json:"amount"`
		} `json:"lines"`
	}
	bad := errors.New("Расширение вернуло неверный график. Проверьте даты, первоночальный взнос и итоговую сумму")
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	expected := t.standard()
	if d.Decode(&wire) != nil || d.Decode(new(any)) != io.EOF || len(wire.Lines) != len(expected.Lines) {
		return plan{}, bad
	}
	var sum int64
	prev := t.Signed
	var p plan
	for i, row := range wire.Lines {
		if row.Num == nil {
			return plan{}, bad
		}
		l := line{*row.Num, row.Due, row.Amount}
		p.Lines = append(p.Lines, l)
		e := expected.Lines[i]
		if l.Num != e.Num || l.Amount < 1 || l.Amount > maxAmount || day(l.Due).IsZero() {
			return plan{}, bad
		}
		if l.Num == 0 {
			if l != e {
				return plan{}, bad
			}
		} else if l.Due <= prev || day(l.Due).Before(day(e.Due).AddDate(0, 0, -7)) || day(l.Due).After(day(e.Due).AddDate(0, 0, 7)) {
			return plan{}, bad
		}
		prev = l.Due
		sum += l.Amount
	}
	if sum != t.Total {
		return plan{}, bad
	}
	return p, nil
}
