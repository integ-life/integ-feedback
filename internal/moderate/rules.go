// Package moderate decides which public comments are obvious spam (docs/comments.md). Criticism, complaints, very
// short comments and any language are fine; whatever is not obvious stays visible.
package moderate

import (
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

type Level int

const (
	Clean   Level = iota // nothing to look at
	Suspect              // the rules cannot tell; the daily check asks the model
	Spam                 // hide
)

// Reasons are stored with a hidden comment and shown to the owner through ReasonLabel.
const (
	Honeypot  = "honeypot"
	Links     = "links"
	Repeated  = "repeated"
	Phrases   = "phrases"
	Ad        = "ad"
	Gibberish = "gibberish"
	Scam      = "scam"
)

var reasonLabels = map[string]string{Honeypot: "填了隐藏字段（机器人）", Links: "刷链接", Repeated: "重复刷屏", Phrases: "垃圾广告用语加联系方式", Ad: "广告", Gibberish: "乱码", Scam: "诈骗"}

func ReasonLabel(reason string) string { return reasonLabels[reason] }

var (
	linkPattern   = regexp.MustCompile(`(?i)\b(?:https?://|www\.)[^\s<>"'\]）)，。]+`)
	markupPattern = regexp.MustCompile(`(?i)\[url=\s*["']?https?:`)
	// An account to contact: an app name followed by an id, or a phone number.
	contactPattern = regexp.MustCompile(`(?i)(?:微信|薇信|威信|\bvx|wechat|whats ?app|telegram|\btg|t\.me/|\bqq|扣扣)[\s号:：加+@]*[a-z0-9_+-]{5,}|\+?\d[\d -]{8,}\d`)
	// Someone writing about spam uses the same words.
	aboutSpam = regexp.MustCompile(`(?i)垃圾|骗子|骗人|举报|投诉|广告|诈骗|小心|别信|spam|scam|fake|report|beware|fraud`)
	phrases   = compile(
		`代开.{0,4}发票`, `刷单`, `日结`, `日赚|日入[过上]?[千万百]|月入[过上]?[千万]`, `稳赚|包赢|包赚`, `博彩|菠菜平台`, `真人荷官|百家乐|老虎机|六合彩|时时彩`, `彩金|首充|首存`, `裸聊|约炮|上门服务|同城约`,
		`办证|刻章`, `网贷|秒批|秒到账|无需征信`, `信用卡套现|花呗套现`, `荐股|牛股|带单|内幕消息`, `代写论文|代发论文`, `高仿|原单`, `免费领取`, `无需经验|在家就能做|轻松赚钱`,
		`online casino|casino bonus|slot gacor|judi online`, `viagra|cialis`, `free spins`, `payday loan|instant loan|loan approval`, `(?:forex|crypto|trading) signals`, `guaranteed (?:profit|returns?|income)`,
		`double your (?:bitcoin|btc|money|crypto)`, `(?:earn|make) (?:up to )?\$ ?\d[\d,]*`, `work from home`, `buy (?:instagram |tiktok |youtube )?(?:followers|likes|backlinks)`, `seo (?:services?|agency|expert)|rank (?:your site )?(?:#1|first) on google`,
		`recover(?:ed)? (?:my |your )?(?:lost|stolen) (?:funds|bitcoin|crypto|money)`, `escort service|hot girls|sexy girls`, `cheap (?:rolex|replica)|replica watches`, `no experience (?:needed|required)`, `limited time offer|act now`)
)

func compile(patterns ...string) []*regexp.Regexp {
	out := make([]*regexp.Regexp, len(patterns))
	for i, p := range patterns {
		out[i] = regexp.MustCompile(`(?i)` + p)
	}
	return out
}

// shortText is the length up to which plain words are never worth a question: "好玩", "Teting", "asdf".
const shortText = 12

// Check applies the cheap rules. copies is how many other recent comments have the same text.
func Check(body string, copies int) (Level, string) {
	text := strings.Map(func(c rune) rune { // zero-width characters are used to split words
		if c == '\u200b' || c == '\u200c' || c == '\u200d' || c == '\u2060' || c == '\ufeff' {
			return -1
		}
		return c
	}, body)
	links, hosts := 0, map[string]bool{}
	for _, link := range linkPattern.FindAllString(text, -1) {
		if !strings.Contains(link, "://") {
			link = "http://" + link
		}
		u, err := url.Parse(link)
		if err == nil && (u.Hostname() == "integ.life" || strings.HasSuffix(u.Hostname(), ".integ.life")) {
			continue // our own pages, usually in a problem report
		}
		links++
		if err == nil {
			hosts[strings.ToLower(u.Hostname())] = true
		}
	}
	rest := utf8.RuneCountInString(strings.Join(strings.Fields(linkPattern.ReplaceAllString(text, "")), " "))
	contact := contactPattern.MatchString(text)
	words := 0
	for _, p := range phrases {
		if p.MatchString(text) {
			words++
		}
	}
	switch {
	case len(markupPattern.FindAllString(text, 3)) >= 2, links >= 5 && len(hosts) >= 3 && rest < 25*links:
		return Spam, Links
	case copies >= 3 && (links > 0 || contact) && utf8.RuneCountInString(text) >= 20, copies >= 10 && utf8.RuneCountInString(text) >= 20:
		return Spam, Repeated
	case words >= 2 && (links > 0 || contact) && !aboutSpam.MatchString(text):
		return Spam, Phrases
	case links == 0 && !contact && words == 0 && utf8.RuneCountInString(text) <= shortText:
		return Clean, ""
	}
	return Suspect, ""
}
