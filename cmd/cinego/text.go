package main

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/mhosseinab/cinego/internal/store"
)

type tw struct {
	w   io.Writer
	err error
}

func (t *tw) f(format string, a ...any) {
	if t.err == nil {
		_, t.err = fmt.Fprintf(t.w, format, a...)
	}
}

func years(s, e int) string {
	switch {
	case s == 0:
		return ""
	case e != 0:
		return fmt.Sprintf(" (%d–%d)", s, e)
	}
	return fmt.Sprintf(" (%d)", s)
}

func textTitle(w io.Writer, t *store.Title) error {
	p := &tw{w: w}
	p.f("%s  %s%s\n", t.ID, t.PrimaryTitle, years(t.StartYear, t.EndYear))
	if t.OriginalTitle != "" && t.OriginalTitle != t.PrimaryTitle {
		p.f("Original:   %s\n", t.OriginalTitle)
	}
	p.f("Kind:       %s\n", t.Kind)
	if t.RuntimeMinutes > 0 {
		p.f("Runtime:    %d min\n", t.RuntimeMinutes)
	}
	if len(t.Genres) > 0 {
		p.f("Genres:     %s\n", strings.Join(t.Genres, ", "))
	}
	if t.Rating != nil {
		p.f("Rating:     %s/10 (%d votes)\n", strconv.FormatFloat(*t.Rating, 'f', -1, 64), t.Votes)
	}
	if t.EpisodeOf != nil {
		p.f("Episode of: %s", t.EpisodeOf.SeriesID)
		if t.EpisodeOf.Season != nil && t.EpisodeOf.Episode != nil {
			p.f(" S%02dE%02d", *t.EpisodeOf.Season, *t.EpisodeOf.Episode)
		}
		p.f("\n")
	}
	if t.EpisodeCount > 0 {
		p.f("Episodes:   %d\n", t.EpisodeCount)
	}
	refs := func(label string, rs []store.PersonRef) {
		if len(rs) == 0 {
			return
		}
		s := make([]string, len(rs))
		for i, r := range rs {
			s[i] = strings.TrimSpace(r.Name + " (" + r.ID + ")")
		}
		p.f("%-11s %s\n", label+":", strings.Join(s, ", "))
	}
	refs("Directors", t.Directors)
	refs("Writers", t.Writers)
	if len(t.Principals) > 0 {
		p.f("Principals:\n")
		for _, c := range t.Principals {
			extra := c.Job
			if len(c.Characters) > 0 {
				extra = strings.Join(c.Characters, " / ")
			}
			p.f("  %-10s %-12s %s  %s\n", c.ID, c.Category, c.Name, extra)
		}
	}
	if len(t.AlternateTitles) > 0 {
		p.f("Also known as:\n")
		for _, a := range t.AlternateTitles {
			tag := strings.Trim(a.Region+"/"+a.Language, "/")
			p.f("  %-6s %s\n", tag, a.Title)
		}
	}
	return p.err
}

func textName(w io.Writer, n *store.Name) error {
	p := &tw{w: w}
	p.f("%s  %s%s\n", n.ID, n.Name, years(n.BirthYear, n.DeathYear))
	if len(n.Professions) > 0 {
		p.f("Professions: %s\n", strings.Join(n.Professions, ", "))
	}
	if len(n.KnownFor) > 0 {
		p.f("Known for:\n")
		for _, k := range n.KnownFor {
			p.f("  %s  %s%s\n", k.ID, k.PrimaryTitle, years(k.StartYear, 0))
		}
	}
	return p.err
}

func textTitleHits(w io.Writer, hs []store.TitleHit) error {
	p := &tw{w: w}
	for _, h := range hs {
		r := ""
		if h.Rating != nil {
			r = fmt.Sprintf("  %s/10, %d votes", strconv.FormatFloat(*h.Rating, 'f', -1, 64), h.Votes)
		}
		p.f("%-11s %-12s %s%s%s\n", h.ID, h.Kind, h.PrimaryTitle, years(h.StartYear, h.EndYear), r)
	}
	if len(hs) == 0 {
		p.f("no results\n")
	}
	return p.err
}

func textNameHits(w io.Writer, hs []store.NameHit) error {
	p := &tw{w: w}
	for _, h := range hs {
		p.f("%-11s %s%s  %s\n", h.ID, h.Name, years(h.BirthYear, h.DeathYear), strings.Join(h.Professions, ","))
	}
	if len(hs) == 0 {
		p.f("no results\n")
	}
	return p.err
}
