package handler

import (
	"context"
	"fmt"
	"strings"
	"unicode"

	"github.com/malarscouterna/scoutrustning/api/internal/auth"
	"github.com/malarscouterna/scoutrustning/api/internal/db"
)

// DBTeamResolver implements auth.TeamResolver using database queries.
type DBTeamResolver struct {
	Q *db.Queries
}

func (r *DBTeamResolver) ResolveTeamsByNames(ctx context.Context, groupID string, names []string) ([]auth.TeamMembership, error) {
	teams, err := r.Q.ListTeamsByNames(ctx, db.ListTeamsByNamesParams{
		GroupID: groupID,
		Names:   names,
	})
	if err != nil {
		return nil, fmt.Errorf("resolve teams: %w", err)
	}
	var memberships []auth.TeamMembership
	for _, t := range teams {
		memberships = append(memberships, auth.TeamMembership{
			TeamID:      t.ID.String(),
			TeamName:    t.Name,
			TeamType:    t.Type,
			AccessLevel: t.AccessLevel,
		})
	}
	return memberships, nil
}

// memberOnlyMembership applies the rules for a team member without a role:
// there is a membership only if the team lets members book, capped at book.
func memberOnlyMembership(m auth.TeamMembership, membersCanBook bool) (auth.TeamMembership, bool) {
	if !membersCanBook || !auth.AccessAtLeast(m.AccessLevel, auth.AccessBook) {
		return auth.TeamMembership{}, false
	}
	m.AccessLevel = auth.CapMemberAccess(m.AccessLevel)
	m.MemberOnly = true
	return m, true
}

func (r *DBTeamResolver) ResolveRolelessTeamsByNames(ctx context.Context, groupID string, names []string) ([]auth.TeamMembership, error) {
	teams, err := r.Q.ListTeamsByNames(ctx, db.ListTeamsByNamesParams{
		GroupID: groupID,
		Names:   names,
	})
	if err != nil {
		return nil, fmt.Errorf("resolve teams: %w", err)
	}
	var memberships []auth.TeamMembership
	for _, t := range teams {
		m, ok := memberOnlyMembership(auth.TeamMembership{
			TeamID: t.ID.String(), TeamName: t.Name, TeamType: t.Type, AccessLevel: t.AccessLevel,
		}, t.MembersCanBook)
		if ok {
			memberships = append(memberships, m)
		}
	}
	return memberships, nil
}

func (r *DBTeamResolver) ResolveTeamsByClaims(ctx context.Context, groupID string, claims []auth.OIDCClaim) ([]auth.TeamMembership, error) {
	// Get all claim mappings for this group
	mappings, err := r.Q.GetTeamClaimMappingsByClaims(ctx, groupID)
	if err != nil {
		return nil, fmt.Errorf("get claim mappings: %w", err)
	}

	// Build lookup: "scope:id" → team membership
	lookup := make(map[string]auth.TeamMembership, len(mappings))
	membersCanBook := make(map[string]bool, len(mappings))
	for _, m := range mappings {
		membersCanBook[m.TeamID.String()] = m.MembersCanBook
		key := m.ClaimScope + ":" + m.ClaimID
		lookup[key] = auth.TeamMembership{
			TeamID:      m.TeamID.String(),
			TeamName:    m.TeamName,
			TeamType:    m.TeamType,
			AccessLevel: m.AccessLevel,
		}
	}

	// Match token claims to mappings
	seen := make(map[string]bool)
	var memberships []auth.TeamMembership
	// Claims with a role go first, so that a role wins over a roleless claim on
	// the same team.
	for _, roleless := range []bool{false, true} {
		for _, c := range claims {
			tm, ok := lookup[c.Scope+":"+c.ID]
			if c.Roleless != roleless || !ok || seen[tm.TeamID] {
				continue
			}
			if roleless {
				if tm, ok = memberOnlyMembership(tm, membersCanBook[tm.TeamID]); !ok {
					continue
				}
			}
			memberships = append(memberships, tm)
			seen[tm.TeamID] = true
		}
	}
	return memberships, nil
}

// humanizeRoleKey turns a Scoutnet role key into a readable team name for
// entity types that do not expose a translated role name.
func humanizeRoleKey(key string) string {
	name := strings.TrimSpace(strings.ReplaceAll(key, "_", " "))
	if name == "" {
		return "Roll"
	}
	runes := []rune(name)
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes)
}

func (r *DBTeamResolver) DefaultAccessForUnknown(ctx context.Context, groupID string) (string, error) {
	settings, err := r.Q.GetGroupSettings(ctx, groupID)
	if err != nil {
		return auth.AccessView, nil
	}
	return settings.DefaultAccessUnknown, nil
}

func (r *DBTeamResolver) GroupExists(ctx context.Context, groupID string) (bool, error) {
	_, err := r.Q.GetGroup(ctx, groupID)
	if err != nil {
		return false, nil
	}
	return true, nil
}

func (r *DBTeamResolver) GroupName(ctx context.Context, groupID string) (string, error) {
	g, err := r.Q.GetGroup(ctx, groupID)
	if err != nil {
		return "", err
	}
	return g.Name, nil
}

func (r *DBTeamResolver) AutoCreateTeams(ctx context.Context, groupID string, claims []auth.OIDCClaim) ([]auth.TeamMembership, error) {
	// Get existing mappings to find unmatched claims
	mappings, err := r.Q.GetTeamClaimMappingsByClaims(ctx, groupID)
	if err != nil {
		return nil, fmt.Errorf("get claim mappings: %w", err)
	}
	existing := make(map[string]bool, len(mappings))
	for _, m := range mappings {
		existing[m.ClaimScope+":"+m.ClaimID] = true
	}

	// Get group defaults
	settings, _ := r.Q.GetGroupSettings(ctx, groupID)
	defaultTroop := auth.AccessBook
	defaultRole := auth.AccessBook
	if settings.GroupID != "" {
		defaultTroop = settings.DefaultAccessTroop
		defaultRole = settings.DefaultAccessRole
	}

	var created []auth.TeamMembership
	for _, c := range claims {
		key := c.Scope + ":" + c.ID
		if existing[key] || c.Roleless {
			continue
		}

		// Determine team type, name, and access level
		var teamType, teamName, accessLevel string
		switch c.Scope {
		case "troop":
			// Only create a new troop team if we know it belongs to this group.
			// If TroopGroupID is empty (null in token), the troop may belong to another
			// group — skip creation but still resolve via existing mappings.
			if c.TroopGroupID != groupID {
				continue
			}
			teamType = "troop"
			teamName = c.Name
			if teamName == "" {
				teamName = "Avdelning " + c.ID
			}
			accessLevel = defaultTroop
		case "group":
			teamType = "role"
			teamName = c.Name
			if teamName == "" {
				// Higher-level entities only expose a role key, not a name.
				teamName = humanizeRoleKey(c.RoleName)
			}
			accessLevel = defaultRole
		default:
			continue
		}

		// Create team
		team, err := r.Q.CreateTeam(ctx, db.CreateTeamParams{
			GroupID: groupID, Name: teamName, Type: teamType, AccessLevel: accessLevel,
		})
		if err != nil {
			// Might conflict on name — skip
			continue
		}

		// Create claim mapping
		r.Q.CreateTeamClaimMapping(ctx, db.CreateTeamClaimMappingParams{
			GroupID: groupID, TeamID: team.ID, ClaimScope: c.Scope, ClaimID: c.ID,
		})

		created = append(created, auth.TeamMembership{
			TeamID: team.ID.String(), TeamName: teamName, TeamType: teamType, AccessLevel: accessLevel,
		})
		existing[key] = true
	}
	return created, nil
}

func (r *DBTeamResolver) CountManagerTeams(ctx context.Context, groupID string) (int, error) {
	count, err := r.Q.CountManagerTeams(ctx, groupID)
	if err != nil {
		return 0, err
	}
	return int(count), nil
}
