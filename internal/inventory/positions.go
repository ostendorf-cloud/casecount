// SPDX-License-Identifier: Elastic-2.0

package inventory

import (
	"context"

	"github.com/google/uuid"
	q "github.com/ostendorf-cloud/casecount/internal/db/sqlcgen"
)

type Position struct {
	q.PositionsRow
	Parents     []uuid.UUID `json:"parents"`
	MoreParents bool        `json:"more_parents"`
}

type containment struct {
	parent   map[uuid.UUID]uuid.UUID
	children map[uuid.UUID][]uuid.UUID
}

func loadContainment(ctx context.Context, tx *q.Queries, b uuid.UUID) (containment, error) {
	links, err := tx.ParentLinks(ctx, b)
	if err != nil {
		return containment{}, err
	}
	tree := containment{parent: make(map[uuid.UUID]uuid.UUID, len(links)), children: make(map[uuid.UUID][]uuid.UUID)}
	for _, link := range links {
		p := *link.ParentID
		tree.parent[link.UnitID] = p
		tree.children[p] = append(tree.children[p], link.UnitID)
	}
	return tree, nil
}

func (tree containment) descendants(roots []uuid.UUID, limit int) ([]uuid.UUID, error) {
	seen := map[uuid.UUID]bool{}
	var ids []uuid.UUID
	for _, root := range roots {
		if !seen[root] {
			seen[root] = true
			ids = append(ids, root)
		}
	}
	for i := 0; i < len(ids); i++ {
		for _, child := range tree.children[ids[i]] {
			if seen[child] {
				continue
			}
			if limit > 0 && len(ids) >= limit {
				return nil, ErrPlan
			}
			seen[child] = true
			ids = append(ids, child)
		}
	}
	return ids, nil
}

func Positions(ctx context.Context, tx *q.Queries, args q.PositionsParams, root *uuid.UUID) ([]Position, error) {
	// Keep links and the page consistent across statements while allowing concurrent readers.
	if _, err := tx.ShareWarehouse(ctx, args.BusinessID); err != nil {
		return nil, err
	}
	tree, err := loadContainment(ctx, tx, args.BusinessID)
	if err != nil {
		return nil, err
	}
	args.AllUnits = root == nil
	if root != nil {
		args.Ids, err = tree.descendants([]uuid.UUID{*root}, 0)
		if err != nil {
			return nil, err
		}
	}
	rows, err := tx.Positions(ctx, args)
	if err != nil {
		return nil, err
	}
	result := make([]Position, len(rows))
	for i, row := range rows {
		parents := []uuid.UUID{}
		p, more := tree.parent[row.ID]
		for ; more && len(parents) < 2; p, more = tree.parent[p] {
			parents = append(parents, p)
		}
		result[i] = Position{PositionsRow: row, Parents: parents, MoreParents: more}
	}
	return result, nil
}
