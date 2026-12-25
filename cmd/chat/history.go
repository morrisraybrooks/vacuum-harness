package main

import (
	"fmt"
	"html"
	"net/http"
	"strings"
)

// handleHistory shows what this machine remembers, in big plain type.
//
// The record exists to answer one question: which nights did I tap out of,
// and at what level. So the reason is the loudest thing on each row, and a
// safeword is coloured differently from an arc that simply ran out — those
// two endings mean opposite things and should never look alike.
func handleHistory(mem *chatMemory) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rows := mem.Recent(100)

		var b strings.Builder
		b.WriteString(`<!DOCTYPE html><html><head><meta charset="utf-8">
<title>Machine — history</title>
<style>
 body{background:#111;color:#eee;font:19px/1.5 system-ui,sans-serif;margin:0;padding:28px}
 h1{font-size:34px;margin:0 0 6px}
 .sub{color:#9a9a9a;font-size:19px;margin-bottom:22px}
 a{color:#e8b63a}
 table{border-collapse:collapse;width:100%;font-size:20px}
 th{text-align:left;color:#9a9a9a;font-size:17px;font-weight:600;padding:8px 14px 8px 0;border-bottom:1px solid #333}
 td{padding:12px 14px 12px 0;border-bottom:1px solid #222;vertical-align:top}
 .r{font-weight:700;font-size:21px}
 .safeword{color:#e8705a}
 .stop{color:#e8b63a}
 .fault{color:#e07a3a}.distress{color:#ff4d4d;font-weight:700}.lost{color:#c08a3a}.unknown{color:#8a8a8a}
 .finished{color:#5fbf7a}
 .peak{font-variant-numeric:tabular-nums;font-size:22px;font-weight:700}
 .goal{color:#bdbdbd;font-size:18px}
 .empty{color:#9a9a9a;font-size:22px;margin-top:30px}
</style></head><body>
<h1>What the machine remembers</h1>
<div class="sub"><a href="/">&larr; back to the console</a></div>`)

		if len(rows) == 0 {
			b.WriteString(`<div class="empty">No finished sessions yet.</div></body></html>`)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(b.String()))
			return
		}

		b.WriteString(`<table><tr>
<th>ended</th><th>how it ended</th><th>peak</th><th>lasted</th>
<th>game</th><th>came</th><th>edges</th><th>goal</th></tr>`)
		for _, s := range rows {
			cls, label := endingLabel(chatOutcome{Reason: s.Reason, Word: s.Word, Detail: s.Detail})
			b.WriteString("<tr>")
			b.WriteString("<td>" + html.EscapeString(shortTime(s.EndedAt)) + "</td>")
			b.WriteString(`<td class="r ` + cls + `">` + html.EscapeString(label) + "</td>")
			b.WriteString(`<td class="peak">` + fmt.Sprintf("%.2f", s.Peak) + "</td>")
			b.WriteString("<td>" + mmss(s.Seconds) + "</td>")
			b.WriteString("<td>" + html.EscapeString(s.Game) + "</td>")
			b.WriteString("<td>" + fmt.Sprint(s.Orgasms) + "</td>")
			b.WriteString("<td>" + fmt.Sprint(s.Edges) + "</td>")
			b.WriteString(`<td class="goal">` + html.EscapeString(s.Goal) + "</td>")
			b.WriteString("</tr>")
		}
		b.WriteString("</table></body></html>")

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(b.String()))
	}
}

// shortTime trims an RFC3339 stamp to what a person reads.
func shortTime(s string) string {
	if len(s) >= 16 {
		return strings.Replace(s[:16], "T", "  ", 1)
	}
	return s
}

// mmss renders a span as minutes and seconds.
func mmss(sec int) string {
	if sec <= 0 {
		return "—"
	}
	return fmt.Sprintf("%d:%02d", sec/60, sec%60)
}

// endingLabel turns an ending into the class the row is painted with and
// the words it reads.
//
// A FAULT SAYS WHY. The Monitor records the rule that fired in its own
// words and nothing ever showed them: the console said "session ended" and
// the history said "fault". Three sessions were diagnosed by guesswork for
// want of this sentence, and two of those guesses were wrong.
//
// Only a fault carries one. A safeword or a finished arc explains itself,
// and an explanation on every row would bury the ones that matter.
func endingLabel(out chatOutcome) (cls, label string) {
	cls, label = "finished", out.Reason
	switch out.Reason {
	case "safeword":
		cls = "safeword"
		if out.Word != "" {
			label = "safeword — \"" + out.Word + "\""
		}
	case "stop button":
		cls = "stop"
	case "grip failure":
		// The anti-detachment backstop fired: the cup's seal was failing
		// while the insert was still engaged. Red, and never the green a
		// clean finish gets — a lost game rendered as "session finished"
		// was a real bug on this page, and this is the same shape.
		cls = "distress"
		label = "grip failure — the cup's seal was going while you were engaged"
	case "fault":
		cls = "fault"
		if d := strings.TrimSpace(out.Detail); d != "" {
			label = "fault — because " + d
		}

	// THE MACHINE STOPPED BECAUSE IT WAS HURTING SOMEBODY. Its own class
	// and its own words: not a safeword, because the person did not choose
	// it, and certainly not "finished". How often this row appears is the
	// most important thing this page can tell anyone.
	case "distress":
		cls = "distress"
		label = "stopped — you reported your body being hurt"
		if d := strings.TrimSpace(out.Detail); d != "" && d != label {
			label = "stopped — " + d
		}

	// A LOST GAME IS NOT A WIN. A denial run that ended in a finish used to
	// render in green as "session finished", indistinguishable from a clean
	// win, because an empty or unknown reason fell through to the finished
	// class.
	case "lost":
		cls = "lost"
		label = "lost"
		if d := strings.TrimSpace(out.Detail); d != "" {
			label = "lost — " + d
		}
	case "won":
		label = "won"
		if d := strings.TrimSpace(out.Detail); d != "" {
			label = "won — " + d
		}

	// AN UNKNOWN OR MISSING REASON IS A GAP IN THE RECORD, not a success.
	// Painting it green is how a lost denial run passed for a good night.
	default:
		if strings.TrimSpace(out.Reason) == "" {
			cls = "unknown"
			label = "ended — no reason recorded"
		}
	}
	return cls, label
}

// historyRowFor is what one ending reads as in the history.
func historyRowFor(out chatOutcome) string {
	_, label := endingLabel(out)
	return label
}
