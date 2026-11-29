// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package web

import (
	"cmp"
	"html/template"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/playbymail/shintolin/internal/game"
	"github.com/playbymail/shintolin/internal/store"
)

// rankedPlayers is how many players a ranking lists.
//
// Ruby: LIMIT 0, 100 in rankings.cgi.
const rankedPlayers = 100

// fragsBlurb explains frags. Ruby: blurb in rankings.cgi.
const fragsBlurb = "Frags measure not just the number of foes killed, " +
	"but the quality of one's opponents. New players begin with " +
	"one frag, and when a character is knocked out, the attacker " +
	"takes half their frags (rounded up)."

// The two things a settlement is ranked by.
const (
	byPopulation = "population"
	byFounded    = "founded"
)

// ranking is one way to rank players or settlements.
type ranking struct {
	settlements bool
	// by is the statistic: a store.Rank* column for players, or
	// byPopulation or byFounded for settlements.
	by string
	// column heads the statistic on the page.
	column string
	// ascending puts the lowest first.
	ascending bool
	// standing leaves out players who are knocked out.
	standing bool
	// ago shows the statistic as a time gone by.
	ago   bool
	blurb string
}

// rankings maps each value of the metric parameter to its ranking.
//
// Ruby: the case on rank in rankings.cgi.
var rankings = map[string]ranking{
	"deaths":   {by: store.RankDeaths, column: "Deaths"},
	"frags":    {by: store.RankFrags, column: "Frags", blurb: fragsBlurb},
	"kills":    {by: store.RankKills, column: "Kills"},
	"points":   {by: store.RankPoints, column: "Points"},
	"revives":  {by: store.RankRevives, column: "Revives"},
	"survival": {by: store.RankLastRevive, column: "Last Revived", ascending: true, standing: true, ago: true},
	"oldies":   {by: store.RankJoined, column: "Joined", ascending: true, ago: true},
	"younguns": {by: store.RankJoined, column: "Joined", ago: true},
	"bigtowns": {settlements: true, by: byPopulation, column: "Population"},
	"newtowns": {settlements: true, by: byFounded, column: "Founded", ago: true},
	"oldtowns": {settlements: true, by: byFounded, column: "Founded", ascending: true, ago: true},
}

// rankingsPage is what rankings.html lays out.
type rankingsPage struct {
	Blurb       string
	Settlements bool
	Columns     []string
	Rows        []rankRow
}

// rankRow is one line of a ranking. Region is set for a settlement.
type rankRow struct {
	Rank   int
	Link   template.HTML
	Region string
	Value  string
}

// rankingsHandler shows the rankings of players and settlements to anyone.
//
// Ruby: rankings.cgi. Differences:
//
//   - With no metric at all the page ranks by frags. The Ruby meant it to,
//     but tested the parameter against nil where a missing one is the
//     empty string, so it showed an empty table. An empty or unknown
//     metric still does; the line of dashes in the list sends one.
//   - Players who are level are in id order, as are settlements; the Ruby
//     left that to MySQL and to an unstable sort.
func (s *server) rankingsHandler(w http.ResponseWriter, r *http.Request) {
	metric := "frags"
	if q := r.URL.Query(); q.Has("metric") {
		metric = q.Get("metric")
	}
	rank, known := rankings[metric]

	page := rankingsPage{Blurb: rank.blurb, Settlements: rank.settlements}
	ok := s.asVisitor(w, r, func(t *game.Turn, _ *store.Session) error {
		if !known {
			return nil
		}
		var err error
		if rank.settlements {
			page.Columns = []string{"Rank", "Name", "Region", rank.column}
			page.Rows, err = rankSettlements(t, rank)
		} else {
			page.Columns = []string{"Rank", "Name", rank.column}
			page.Rows, err = rankPlayers(t, rank)
		}
		return err
	})
	if ok {
		s.render(w, r, "rankings.html", page)
	}
}

// rankPlayers lists the first hundred active players by a statistic.
func rankPlayers(t *game.Turn, rank ranking) ([]rankRow, error) {
	ranked, err := t.Tx.RankedUsers(rank.by, rank.ascending, rank.standing, rankedPlayers)
	if err != nil {
		return nil, err
	}
	var rows []rankRow
	for i, p := range ranked {
		link, err := t.UserLink(p.User, false, false)
		if err != nil {
			return nil, err
		}
		row := rankRow{Rank: i + 1, Link: template.HTML(link), Value: strconv.FormatInt(p.Value, 10)}
		if rank.ago {
			row.Value = game.Ago(time.Unix(p.Value, 0), t.Now)
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// rankSettlements lists every settlement by its population or its age.
func rankSettlements(t *game.Turn, rank ranking) ([]rankRow, error) {
	all, err := t.Tx.AllSettlements()
	if err != nil {
		return nil, err
	}
	type scored struct {
		s     *store.Settlement
		score int64
	}
	towns := make([]scored, 0, len(all))
	for _, st := range all {
		score := st.Founded.Unix()
		if rank.by == byPopulation {
			ids, err := t.Tx.InhabitantIDs(st.ID)
			if err != nil {
				return nil, err
			}
			score = int64(len(ids))
		}
		towns = append(towns, scored{st, score})
	}
	slices.SortStableFunc(towns, func(a, b scored) int {
		if rank.ascending {
			return cmp.Compare(a.score, b.score)
		}
		return cmp.Compare(b.score, a.score)
	})

	var rows []rankRow
	for i, town := range towns {
		link, err := t.SettlementLink(town.s)
		if err != nil {
			return nil, err
		}
		region, err := t.SettlementRegion(town.s)
		if err != nil {
			return nil, err
		}
		row := rankRow{Rank: i + 1, Link: template.HTML(link), Region: region, Value: strconv.FormatInt(town.score, 10)}
		if rank.ago {
			row.Value = game.Ago(town.s.Founded, t.Now)
		}
		rows = append(rows, row)
	}
	return rows, nil
}
