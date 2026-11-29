// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"fmt"
	"time"

	"github.com/playbymail/shintolin/internal/data"
	"zombiezen.com/go/sqlite"
)

// User is a row of users: the part of a player that actions read and write.
type User struct {
	ID       int
	Name     string
	Password string
	Active   bool
	X, Y, Z  int
	HP       int
	MaxHP    int
	// APTenths is the player's AP in tenths: 1000 is 100.0 AP. The
	// original column was float(4,1), and say costs 0.2 AP.
	APTenths   int
	Hunger     int
	LastAction time.Time
	CraftXP    int
	WarriorXP  int
	HerbalXP   int
	WanderXP   int
	Donated    bool
	// IsAdmin lets the player use the map editor.
	IsAdmin bool
}

// Account is a row of accounts: a player's profile and statistics. It has
// the same id as the player's User.
type Account struct {
	ID          int
	Email       string
	Website     string
	Joined      time.Time
	Kills       int
	Points      int
	LastRevive  time.Time
	Description string
	Image       string
	Deaths      int
	Revives     int
	Frags       int
	// SettlementID is 0 for a player who belongs to no settlement.
	SettlementID int
	// Vote is the id of the player this one supports as leader, or 0.
	Vote int
}

// NewUser is what CreateUser needs to make a player.
type NewUser struct {
	Name     string
	Password string // already hashed
	Email    string
	X, Y     int
	// SettlementID is the settlement the player joins at once, or 0.
	SettlementID int
	// Now becomes the join date, the last revive date and the last action.
	Now time.Time
}

const userColumns = `id, name, password, active, x, y, z, hp, maxhp, ap_tenths,
	hunger, lastaction, craft_xp, warrior_xp, herbal_xp, wander_xp, donated, is_admin`

// userColumnCount is the number of columns in userColumns.
const userColumnCount = 18

func scanUser(stmt *sqlite.Stmt) *User {
	return &User{
		ID:         stmt.ColumnInt(0),
		Name:       stmt.ColumnText(1),
		Password:   stmt.ColumnText(2),
		Active:     stmt.ColumnBool(3),
		X:          stmt.ColumnInt(4),
		Y:          stmt.ColumnInt(5),
		Z:          stmt.ColumnInt(6),
		HP:         stmt.ColumnInt(7),
		MaxHP:      stmt.ColumnInt(8),
		APTenths:   stmt.ColumnInt(9),
		Hunger:     stmt.ColumnInt(10),
		LastAction: fromUnix(stmt.ColumnInt64(11)),
		CraftXP:    stmt.ColumnInt(12),
		WarriorXP:  stmt.ColumnInt(13),
		HerbalXP:   stmt.ColumnInt(14),
		WanderXP:   stmt.ColumnInt(15),
		Donated:    stmt.ColumnBool(16),
		IsAdmin:    stmt.ColumnBool(17),
	}
}

// oneUser runs a query that selects at most one user.
func (tx *Tx) oneUser(query string, args ...any) (*User, error) {
	var u *User
	err := tx.query(query, func(stmt *sqlite.Stmt) error {
		u = scanUser(stmt)
		return nil
	}, args...)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, fmt.Errorf("user: %w", ErrNotFound)
	}
	return u, nil
}

// CreateUser adds a player and the matching account row, and returns the
// new id. Every column not in NewUser takes its default: 50 hp, 100 AP,
// hunger 9, one frag. It returns ErrNameTaken if the name is in use; names
// differ only by case count as the same name.
//
// Ruby: the two mysql_insert calls in signup.cgi. The Ruby then read the
// new id back by name; here it comes from the insert.
func (tx *Tx) CreateUser(n NewUser) (int, error) {
	_, taken, err := tx.queryInt("SELECT 1 FROM users WHERE name = ?", n.Name)
	if err != nil {
		return 0, err
	}
	if taken {
		return 0, fmt.Errorf("user %q: %w", n.Name, ErrNameTaken)
	}
	err = tx.exec(`INSERT INTO users (name, password, x, y, lastaction) VALUES (?, ?, ?, ?, ?)`,
		n.Name, n.Password, n.X, n.Y, unix(n.Now))
	if err != nil {
		return 0, err
	}
	id := int(tx.conn.LastInsertRowID())
	err = tx.exec(`INSERT INTO accounts (id, email, joined, lastrevive, settlement_id)
		VALUES (?, ?, ?, ?, ?)`,
		id, n.Email, unix(n.Now), unix(n.Now), n.SettlementID)
	if err != nil {
		return 0, err
	}
	return id, nil
}

// UserByID returns the user with the given id, or ErrNotFound.
//
// Ruby: mysql_user.
func (tx *Tx) UserByID(id int) (*User, error) {
	return tx.oneUser("SELECT "+userColumns+" FROM users WHERE id = ?", id)
}

// UserByName returns the user with the given name, ignoring case, or
// ErrNotFound.
//
// Ruby: mysql_user_id, which returned only the id.
func (tx *Tx) UserByName(name string) (*User, error) {
	return tx.oneUser("SELECT "+userColumns+" FROM users WHERE name = ?", name)
}

// users runs a query that selects users.
func (tx *Tx) users(query string, args ...any) ([]*User, error) {
	var users []*User
	err := tx.query(query, func(stmt *sqlite.Stmt) error {
		users = append(users, scanUser(stmt))
		return nil
	}, args...)
	return users, err
}

// UsersAt returns the active users on a tile and floor, in id order.
//
// Ruby: the mysql_select('users', {x, y, z, active}) calls in
// describe_occupants and html_forms. Those left out the viewer with a NOT
// clause; the caller does that here.
func (tx *Tx) UsersAt(x, y, z int) ([]*User, error) {
	return tx.users("SELECT "+userColumns+` FROM users
		WHERE x = ? AND y = ? AND z = ? AND active = 1 ORDER BY id`, x, y, z)
}

// ActiveUsers returns every active user, in id order.
//
// Ruby: mysql_select('users', {'active'=>1}) in tick_restore_ap.
func (tx *Tx) ActiveUsers() ([]*User, error) {
	return tx.users("SELECT " + userColumns + " FROM users WHERE active = 1 ORDER BY id")
}

// UsersInPlay returns the active users whose AP is not exactly fullAPTenths
// or who have acted since the given time, in id order. They are the ones
// who get hungry.
//
// Ruby: the query in tick_hunger.
func (tx *Tx) UsersInPlay(fullAPTenths int, since time.Time) ([]*User, error) {
	return tx.users("SELECT "+userColumns+` FROM users
		WHERE active = 1 AND (ap_tenths <> ? OR lastaction > ?) ORDER BY id`,
		fullAPTenths, unix(since))
}

// DeactivateIdle marks as inactive every user who has not acted since the
// given time.
//
// Ruby: tick_inactive.
func (tx *Tx) DeactivateIdle(since time.Time) error {
	return tx.exec("UPDATE users SET active = 0 WHERE lastaction < ?", unix(since))
}

// AccountByID returns the account with the given id, or ErrNotFound.
//
// Ruby: mysql_row('accounts', id), as in User#mysql_2.
func (tx *Tx) AccountByID(id int) (*Account, error) {
	var a *Account
	err := tx.query(`SELECT id, email, website, joined, kills, points, lastrevive,
		description, image, deaths, revives, frags, settlement_id, vote
		FROM accounts WHERE id = ?`,
		func(stmt *sqlite.Stmt) error {
			a = &Account{
				ID:           stmt.ColumnInt(0),
				Email:        stmt.ColumnText(1),
				Website:      stmt.ColumnText(2),
				Joined:       fromUnix(stmt.ColumnInt64(3)),
				Kills:        stmt.ColumnInt(4),
				Points:       stmt.ColumnInt(5),
				LastRevive:   fromUnix(stmt.ColumnInt64(6)),
				Description:  stmt.ColumnText(7),
				Image:        stmt.ColumnText(8),
				Deaths:       stmt.ColumnInt(9),
				Revives:      stmt.ColumnInt(10),
				Frags:        stmt.ColumnInt(11),
				SettlementID: stmt.ColumnInt(12),
				Vote:         stmt.ColumnInt(13),
			}
			return nil
		}, id)
	if err != nil {
		return nil, err
	}
	if a == nil {
		return nil, fmt.Errorf("account: %w", ErrNotFound)
	}
	return a, nil
}

// ChangeAP adds tenths (tenths of an AP, negative to spend) to a user's AP
// and returns the amount it actually changed by. AP stays between
// -data.MaxAP and +data.MaxAP: spending can take a player into debt.
//
// Ruby: mysql_change_ap.
func (tx *Tx) ChangeAP(userID, tenths int) (int, error) {
	bound := data.MaxAP * 10
	if tenths <= 0 {
		bound = -bound
	}
	return tx.bounded("users", "ap_tenths", "id = ?1", []any{userID}, tenths, bound)
}

// maxXP is the most of one kind of experience a player can hold.
const maxXP = 1000

// xpColumns maps a kind of experience to its column.
var xpColumns = map[string]string{
	data.XPCraft:   "craft_xp",
	data.XPHerbal:  "herbal_xp",
	data.XPWander:  "wander_xp",
	data.XPWarrior: "warrior_xp",
}

// GiveXP adds xp of one kind (data.XPCraft and so on) to a user, up to a
// total of 1000, and returns the amount actually added. The sign of xp is
// ignored, as it was in the original.
//
// Ruby: mysql_give_xp. That also turned a fractional amount into a whole
// one at random (rand_to_i), which is a rule and so is left to the caller.
func (tx *Tx) GiveXP(userID int, kind string, xp int) (int, error) {
	column, ok := xpColumns[kind]
	if !ok {
		return 0, fmt.Errorf("xp kind %q: %w", kind, ErrBadColumn)
	}
	if xp < 0 {
		xp = -xp
	}
	return tx.bounded("users", column, "id = ?1", []any{userID}, xp, maxXP)
}

// SpendXP takes xp of one kind from a user, stopping at zero, and returns
// the amount actually taken.
//
// Ruby: the mysql_bounded_update('users', xp_field, user_id, -xp_cost, 0)
// in buy_skill.
func (tx *Tx) SpendXP(userID int, kind string, xp int) (int, error) {
	column, ok := xpColumns[kind]
	if !ok {
		return 0, fmt.Errorf("xp kind %q: %w", kind, ErrBadColumn)
	}
	if xp < 0 {
		xp = -xp
	}
	taken, err := tx.bounded("users", column, "id = ?1", []any{userID}, -xp, 0)
	return -taken, err
}

// The user columns ChangeUserStat can change.
const (
	UserHP     = "hp"
	UserMaxHP  = "maxhp"
	UserHunger = "hunger"
)

// ChangeUserStat adds change to one of a user's hp, maxhp or hunger,
// stopping at bound, and returns the amount it actually changed by. A
// positive change treats bound as a ceiling, a negative one as a floor.
//
// Ruby: the mysql_bounded_update('users', ...) calls in feed, heal and
// tick_hunger.
func (tx *Tx) ChangeUserStat(userID int, column string, change, bound int) (int, error) {
	switch column {
	case UserHP, UserMaxHP, UserHunger:
	default:
		return 0, fmt.Errorf("user column %q: %w", column, ErrBadColumn)
	}
	return tx.bounded("users", column, "id = ?1", []any{userID}, change, bound)
}

// The account columns ChangeAccountStat can change.
const (
	AccountKills   = "kills"
	AccountDeaths  = "deaths"
	AccountRevives = "revives"
	AccountFrags   = "frags"
	AccountPoints  = "points"
)

// ChangeAccountStat adds change to one of a player's statistics and returns
// the amount it actually changed by. The value never goes below zero.
//
// Ruby: mysql_change_stat, and the frags updates in transfer_frags.
func (tx *Tx) ChangeAccountStat(userID int, column string, change int) (int, error) {
	switch column {
	case AccountKills, AccountDeaths, AccountRevives, AccountFrags, AccountPoints:
	default:
		return 0, fmt.Errorf("account column %q: %w", column, ErrBadColumn)
	}
	bound := noUpperBound
	if change < 0 {
		bound = 0
	}
	return tx.bounded("accounts", column, "id = ?1", []any{userID}, change, bound)
}

// HasSkill reports whether the user has bought the skill.
//
// Ruby: the database half of has_skill?. The other half, that no skill and
// the pseudo-skill :default always count as held, is a rule.
func (tx *Tx) HasSkill(userID, skillID int) (bool, error) {
	_, found, err := tx.queryInt(
		"SELECT 1 FROM skills WHERE user_id = ? AND skill_id = ?", userID, skillID)
	return found, err
}

// SkillIDs returns the ids of the skills a user has, in order.
func (tx *Tx) SkillIDs(userID int) ([]int, error) {
	var ids []int
	err := tx.query("SELECT skill_id FROM skills WHERE user_id = ? ORDER BY skill_id",
		func(stmt *sqlite.Stmt) error {
			ids = append(ids, stmt.ColumnInt(0))
			return nil
		}, userID)
	return ids, err
}

// AddSkill gives the user a skill. Giving a skill twice changes nothing.
//
// Ruby: mysql_insert('skills', ...) in buy_skill.
func (tx *Tx) AddSkill(userID, skillID int) error {
	return tx.exec("INSERT OR IGNORE INTO skills (user_id, skill_id) VALUES (?, ?)", userID, skillID)
}

// RemoveSkill takes a skill from the user.
//
// Ruby: mysql_delete('skills', ...) in sell_skill.
func (tx *Tx) RemoveSkill(userID, skillID int) error {
	return tx.exec("DELETE FROM skills WHERE user_id = ? AND skill_id = ?", userID, skillID)
}

// SetPassword replaces a user's stored password hash.
func (tx *Tx) SetPassword(userID int, hash string) error {
	if err := tx.exec("UPDATE users SET password = ? WHERE id = ?", hash, userID); err != nil {
		return err
	}
	if !tx.changed() {
		return fmt.Errorf("user %d: %w", userID, ErrNotFound)
	}
	return nil
}

// SetActive marks a user as active or not. An inactive user has not played
// for five days and is not shown on the map.
//
// Ruby: mysql_update('users', UserID, {'active'=>1}) in game.cgi, and
// tick_inactive.
func (tx *Tx) SetActive(userID int, active bool) error {
	return tx.exec("UPDATE users SET active = ? WHERE id = ?", active, userID)
}

// CountActiveUsers returns the number of active users.
//
// Ruby: the first COUNT(*) query in index.cgi.
func (tx *Tx) CountActiveUsers() (int, error) {
	n, _, err := tx.queryInt("SELECT COUNT(*) FROM users WHERE active = 1")
	return n, err
}

// SetDonated records whether a user has donated. A donor is exempt from
// the IP limit.
//
// Ruby: the UPDATE in mondo.cgi.
func (tx *Tx) SetDonated(userID int, donated bool) error {
	if err := tx.exec("UPDATE users SET donated = ? WHERE id = ?", donated, userID); err != nil {
		return err
	}
	if !tx.changed() {
		return fmt.Errorf("user %d: %w", userID, ErrNotFound)
	}
	return nil
}

// SetPosition puts a user at (x, y) on floor z.
//
// Ruby: mysql_update('users', user_id, {'x'=>x, 'y'=>y, 'z'=>z}) in move.
func (tx *Tx) SetPosition(userID, x, y, z int) error {
	if err := tx.exec("UPDATE users SET x = ?, y = ?, z = ? WHERE id = ?", x, y, z, userID); err != nil {
		return err
	}
	if !tx.changed() {
		return fmt.Errorf("user %d: %w", userID, ErrNotFound)
	}
	return nil
}

// SetLastAction records when a user last did something. The messages a
// user sees are those posted since shortly before then.
//
// Ruby: mysql_update('users', id, {'lastaction'=>:Now}) in game.cgi.
func (tx *Tx) SetLastAction(userID int, now time.Time) error {
	return tx.exec("UPDATE users SET lastaction = ? WHERE id = ?", unix(now), userID)
}

// SetHP sets a user's hp, or returns ErrNotFound.
//
// Ruby: the mysql_update('users', id, {'hp' => ...}) calls in deal_damage
// and revive.
func (tx *Tx) SetHP(userID, hp int) error {
	if err := tx.exec("UPDATE users SET hp = ? WHERE id = ?", hp, userID); err != nil {
		return err
	}
	if !tx.changed() {
		return fmt.Errorf("user %d: %w", userID, ErrNotFound)
	}
	return nil
}

// SetLastRevive records when a player was last revived.
//
// Ruby: mysql_update('accounts', id, {'lastrevive' => :Today}) in revive.
func (tx *Tx) SetLastRevive(userID int, now time.Time) error {
	return tx.exec("UPDATE accounts SET lastrevive = ? WHERE id = ?", unix(now), userID)
}

// MoveUsersOutside puts everyone at (x, y) on the ground floor.
//
// Ruby: mysql_update('users', {x, y}, {'z' => 0}) in destroy_building.
func (tx *Tx) MoveUsersOutside(x, y int) error {
	return tx.exec("UPDATE users SET z = 0 WHERE x = ? AND y = ?", x, y)
}

// SetSettlement makes a player a member of a settlement, or of none when
// settlementID is 0. It returns ErrNotFound for a player with no account.
//
// Ruby: mysql_update('accounts', id, {'settlement_id' => ...}) in join and
// leave.
func (tx *Tx) SetSettlement(userID, settlementID int) error {
	if err := tx.exec("UPDATE accounts SET settlement_id = ? WHERE id = ?", settlementID, userID); err != nil {
		return err
	}
	if !tx.changed() {
		return fmt.Errorf("account %d: %w", userID, ErrNotFound)
	}
	return nil
}

// SetVote records which player this one supports as leader of their
// settlement. It returns ErrNotFound for a player with no account.
//
// Ruby: mysql_update('accounts', id, {'vote' => ...}) in vote.
func (tx *Tx) SetVote(userID, candidateID int) error {
	if err := tx.exec("UPDATE accounts SET vote = ? WHERE id = ?", candidateID, userID); err != nil {
		return err
	}
	if !tx.changed() {
		return fmt.Errorf("account %d: %w", userID, ErrNotFound)
	}
	return nil
}

// SetAdmin records whether a user is an administrator, who may use the map
// editor.
//
// Ruby: nothing; edit-map.cgi was open to anyone.
func (tx *Tx) SetAdmin(userID int, admin bool) error {
	if err := tx.exec("UPDATE users SET is_admin = ? WHERE id = ?", admin, userID); err != nil {
		return err
	}
	if !tx.changed() {
		return fmt.Errorf("user %d: %w", userID, ErrNotFound)
	}
	return nil
}

// SetAP sets a user's AP, in tenths, whatever the limits say.
//
// Ruby: mysql_update('users', admin, {'ap'=>999}) in admin.cgi.
func (tx *Tx) SetAP(userID, tenths int) error {
	if err := tx.exec("UPDATE users SET ap_tenths = ? WHERE id = ?", tenths, userID); err != nil {
		return err
	}
	if !tx.changed() {
		return fmt.Errorf("user %d: %w", userID, ErrNotFound)
	}
	return nil
}

// Donors returns every user who has donated, in id order.
//
// Ruby: mysql_select('users', {'donated'=>1}) in mondo.cgi.
func (tx *Tx) Donors() ([]*User, error) {
	return tx.users("SELECT " + userColumns + " FROM users WHERE donated = 1 ORDER BY id")
}

// Admins returns every administrator, in id order.
func (tx *Tx) Admins() ([]*User, error) {
	return tx.users("SELECT " + userColumns + " FROM users WHERE is_admin = 1 ORDER BY id")
}

// SetDescription replaces the description on a player's profile. It
// returns ErrNotFound for a player with no account.
//
// Ruby: mysql_update('accounts', id, {'description' => ...}) in
// profile.cgi.
func (tx *Tx) SetDescription(userID int, description string) error {
	if err := tx.exec("UPDATE accounts SET description = ? WHERE id = ?", description, userID); err != nil {
		return err
	}
	if !tx.changed() {
		return fmt.Errorf("account %d: %w", userID, ErrNotFound)
	}
	return nil
}

// SetImage replaces the address of the picture on a player's profile. It
// returns ErrNotFound for a player with no account.
//
// Ruby: mysql_update('accounts', id, {'image' => ...}) in profile.cgi.
func (tx *Tx) SetImage(userID int, image string) error {
	if err := tx.exec("UPDATE accounts SET image = ? WHERE id = ?", image, userID); err != nil {
		return err
	}
	if !tx.changed() {
		return fmt.Errorf("account %d: %w", userID, ErrNotFound)
	}
	return nil
}

// The statistics RankedUsers can rank by. RankJoined and RankLastRevive are
// times, as Unix seconds.
const (
	RankFrags      = "frags"
	RankDeaths     = "deaths"
	RankKills      = "kills"
	RankPoints     = "points"
	RankRevives    = "revives"
	RankJoined     = "joined"
	RankLastRevive = "lastrevive"
)

// RankedUser is a player and the statistic they are ranked by.
type RankedUser struct {
	User  *User
	Value int64
}

// RankedUsers returns the first limit active players in order of one of
// their statistics, highest first unless ascending. standing leaves out the
// players who are knocked out. Players who are level are in id order.
//
// Ruby: the query on users and accounts in rankings.cgi.
func (tx *Tx) RankedUsers(column string, ascending, standing bool, limit int) ([]RankedUser, error) {
	switch column {
	case RankFrags, RankDeaths, RankKills, RankPoints, RankRevives, RankJoined, RankLastRevive:
	default:
		return nil, fmt.Errorf("account column %q: %w", column, ErrBadColumn)
	}
	where, order := "active = 1", "DESC"
	if standing {
		where += " AND hp <> 0"
	}
	if ascending {
		order = "ASC"
	}
	var ranked []RankedUser
	err := tx.query("SELECT "+userColumns+`, rank_value FROM users
		JOIN (SELECT id AS account_id, `+column+` AS rank_value FROM accounts) ON account_id = users.id
		WHERE `+where+" ORDER BY rank_value "+order+", users.id LIMIT ?",
		func(stmt *sqlite.Stmt) error {
			ranked = append(ranked, RankedUser{User: scanUser(stmt), Value: stmt.ColumnInt64(userColumnCount)})
			return nil
		}, limit)
	return ranked, err
}
