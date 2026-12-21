package main

import (
	"crypto/rand"
	"elevenbox/internal/core"
	"elevenbox/internal/model"
	"encoding/hex"
	"errors"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode"
)

type PendingDeepLinkSummary struct {
	PendingID     string `json:"pendingId"`
	Scheme        string `json:"scheme"`
	MaskedURL     string `json:"maskedUrl"`
	Host          string `json:"host"`
	SuggestedName string `json:"suggestedName,omitempty"`
	ReceivedAt    string `json:"receivedAt"`
}
type pendingLink struct {
	summary PendingDeepLinkSummary
	raw     string
	expires time.Time
}
type linkQueue struct {
	sync.Mutex
	items []pendingLink
}

func (q *linkQueue) prune(now time.Time) {
	for len(q.items) > 0 && !now.Before(q.items[0].expires) {
		q.items[0] = pendingLink{}
		q.items = q.items[1:]
	}
}

func parseLink(input string, compat bool) (pendingLink, bool) {
	var empty pendingLink
	if len(input) > 8192 {
		return empty, false
	}
	u, err := url.Parse(input)
	if err != nil || u.User != nil || u.Host != "install-config" || u.Path != "" || u.Fragment != "" {
		return empty, false
	}
	if u.Scheme != "elevenbox" && !(compat && (u.Scheme == "clash" || u.Scheme == "clashmeta")) {
		return empty, false
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(q["url"]) != 1 || len(q["name"]) > 1 {
		return empty, false
	}
	raw := q.Get("url")
	addr, err := url.Parse(raw)
	if err != nil || addr.Hostname() == "" || addr.User != nil || addr.Fragment != "" || (addr.Scheme != "https" && addr.Scheme != "http") || strings.ContainsAny(raw, " \t\r\n\\") {
		return empty, false
	}
	name := q.Get("name")
	if len(name) > 160 || strings.IndexFunc(name, unicode.IsControl) >= 0 || strings.ContainsAny(name, "?&=/@") || core.Redact(name) != name {
		name = ""
	}
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return empty, false
	}
	now := time.Now()
	summary := PendingDeepLinkSummary{hex.EncodeToString(id), u.Scheme, addr.Scheme + "://" + addr.Host + "/••••", addr.Host, name, now.Format(time.RFC3339)}
	return pendingLink{summary, raw, now.Add(5 * time.Minute)}, true
}

func (a *App) enqueueLinks(args []string) {
	if len(args) != 1 {
		return
	}
	item, ok := parseLink(args[0], a.store.GetState().Settings.AssociateClashScheme)
	if !ok {
		return
	}
	q := &a.links
	q.Lock()
	q.prune(time.Now())
	if len(q.items) >= 16 {
		q.Unlock()
		return
	}
	for _, other := range q.items {
		if other.raw == item.raw {
			q.Unlock()
			return
		}
	}
	q.items = append(q.items, item)
	q.Unlock()
	time.AfterFunc(5*time.Minute, func() { q.Lock(); q.prune(time.Now()); q.Unlock() })
	a.emit("deeplink:pending", map[string]string{"pendingId": item.summary.PendingID})
}

func (a *App) GetPendingDeepLink() *PendingDeepLinkSummary {
	q := &a.links
	q.Lock()
	defer q.Unlock()
	q.prune(time.Now())
	if len(q.items) == 0 {
		return nil
	}
	s := q.items[0].summary
	return &s
}

func (q *linkQueue) take(id string) (pendingLink, error) {
	q.Lock()
	defer q.Unlock()
	q.prune(time.Now())
	if len(q.items) == 0 || q.items[0].summary.PendingID != id {
		return pendingLink{}, errors.New("链接已过期或已处理，请重新打开")
	}
	item := q.items[0]
	q.items[0] = pendingLink{}
	q.items = q.items[1:]
	return item, nil
}

func (a *App) DismissPendingDeepLink(id string) error {
	_, err := a.links.take(id)
	return err
}
func (a *App) ConfirmPendingDeepLink(id, name string) (int, error) {
	item, err := a.links.take(id)
	if err != nil {
		return 0, err
	}
	if len(name) > 160 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return 0, errors.New("分组名无效")
	}
	count, err := a.importContent(name, item.raw, true)
	if err != nil {
		return 0, errors.New("导入失败，请检查订阅是否重复、为空或无法访问")
	}
	return count, nil
}

type SchemeAssociationStatus struct {
	ElevenboxRegistered bool   `json:"elevenboxRegistered"`
	ClashRegistered     bool   `json:"clashRegistered"`
	Supported           bool   `json:"supported"`
	NeedsSystemSettings bool   `json:"needsSystemSettings"`
	Detail              string `json:"detail,omitempty"`
}

func (a *App) GetSchemeAssociationStatus() SchemeAssociationStatus { return schemeStatus() }
func (a *App) SetClashSchemeAssociation(enabled bool) error {
	a.schemeMu.Lock()
	defer a.schemeMu.Unlock()
	prev := a.store.GetState().Settings.AssociateClashScheme
	if err := setScheme("clash", enabled); err != nil {
		return err
	}
	if err := setScheme("clashmeta", enabled); err != nil {
		_ = setScheme("clash", prev)
		return err
	}
	if err := a.store.Update(func(s *model.AppState) { s.Settings.AssociateClashScheme = enabled }); err != nil {
		_ = setScheme("clash", prev)
		_ = setScheme("clashmeta", prev)
		return errors.New("无法保存协议设置")
	}
	return nil
}
