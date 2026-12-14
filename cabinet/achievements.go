package cabinet

import (
	"github.com/darkuni/jackal-arcade-recomp/internal/achieve"
)

// Jackal's achievements are MonroeWorld's own set. The counts come from the
// Jackal+ tracker, which follows the game's own scoring calls.
const achievementGame = "jackal"

var achievementList = []achieve.Def{
	{ID: 1, Title: "First Strike", Desc: "Destroy an enemy", Points: 3},
	{ID: 2, Title: "Search and Rescue", Desc: "Pick up a prisoner of war", Points: 5},
	{ID: 3, Title: "Full Load", Desc: "Carry 8 prisoners at once", Points: 10},
	{ID: 4, Title: "Freedom Fighter", Desc: "Pick up 30 prisoners in one game", Points: 25},
	{ID: 5, Title: "Demolition Crew", Desc: "Destroy 50 enemies in one game", Points: 10},
	{ID: 6, Title: "Scorched Earth", Desc: "Destroy 150 enemies in one game", Points: 25},
	{ID: 7, Title: "Big Target", Desc: "Earn 1,000 or more for one award", Points: 10},
	{ID: 8, Title: "Untouchable", Desc: "Score 10,000 without losing a jeep", Points: 10},
	{ID: 9, Title: "Field Promotion", Desc: "Score 30,000", Points: 10},
	{ID: 10, Title: "Mission Accomplished", Desc: "Score 100,000", Points: 50},
}

type achRun struct {
	started bool
}

// stockDIPs: achievements count with the factory difficulty and lives.
func (a *Cabinet) stockDIPs() (bool, string) {
	if a.b.DSW2&0x03 != 0x02 {
		return false, "ACHIEVEMENTS NEED 3 LIVES (DIP SW2)"
	}
	if a.b.DSW2&0x60 < 0x40 {
		return false, "ACHIEVEMENTS NEED NORMAL OR EASIER DIFFICULTY"
	}
	return true, ""
}

func (a *Cabinet) checkAchievements() {
	c := a.tr.Game
	score := a.tr.Score()
	if c.Kills >= 1 {
		a.ach.Unlock(1)
	}
	if c.POWs >= 1 {
		a.ach.Unlock(2)
	}
	if c.MostPOWs >= 8 {
		a.ach.Unlock(3)
	}
	if c.POWs >= 30 {
		a.ach.Unlock(4)
	}
	if c.Kills >= 50 {
		a.ach.Unlock(5)
	}
	if c.Kills >= 150 {
		a.ach.Unlock(6)
	}
	if c.BestKill >= 1000 || c.BonusPts > 0 && a.tr.BestBonus >= 1000 {
		a.ach.Unlock(7)
	}
	if score >= 10000 && c.Deaths == 0 {
		a.ach.Unlock(8)
	}
	if score >= 30000 {
		a.ach.Unlock(9)
	}
	if score >= 100000 {
		a.ach.Unlock(10)
	}
}
