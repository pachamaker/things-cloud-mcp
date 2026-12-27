package main

import (
	"context"
	"encoding/json"
	"time"

	things "github.com/arthursoares/things-cloud-sdk"
	"github.com/arthursoares/things-cloud-sdk/sync"
)

const maxRelatedTitleBytes = 1024

type taskNames struct {
	projects, areas, tags map[string]string
	parents               map[string]bool
}

func newTaskNames() taskNames {
	return taskNames{projects: map[string]string{}, areas: map[string]string{}, tags: map[string]string{}, parents: map[string]bool{}}
}

func (n taskNames) apply(o *taskOutput) {
	o.ProjectTitle = n.projects[o.ProjectID]
	if n.parents[o.ProjectID] {
		o.ParentTaskID = o.ProjectID
	}
	o.AreaTitle = n.areas[o.AreaID]
	budget := maxReadBytes
	for _, id := range o.Tags {
		title := n.tags[id]
		budget -= len(title)
		if title == "" || budget < 0 {
			o.TagTitles = nil
			return
		}
		o.TagTitles = append(o.TagTitles, title)
	}
}

func (o *taskOutput) dropNames() {
	o.ProjectTitle, o.AreaTitle, o.ParentTaskID, o.TagTitles = "", "", "", nil
}

// Resolve direct IDs only, under the same sync gate as the selected page.
// project_id historically also carries a parent to-do UUID.
func resolveTaskNames(ctx context.Context, r readModel, items []taskSummaryOutput) error {
	if len(items) == 0 {
		return nil
	}
	n := newTaskNames()
	if _, ok := r.mirror.(*sync.State); ok {
		db, err := openPageDB(mirrorDB.path)
		if err != nil {
			return err
		}
		defer db.Close()
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		if err := n.load(ctx, db, items); err != nil {
			return err
		}
	} else {
		areas, err := r.mirror.AllAreas()
		if err != nil {
			return err
		}
		for _, a := range areas {
			if len(a.Title) <= maxRelatedTitleBytes {
				n.areas[a.UUID] = a.Title
			}
		}
		tags, err := r.mirror.AllTags()
		if err != nil {
			return err
		}
		for _, tag := range tags {
			if len(tag.Title) <= maxRelatedTitleBytes {
				n.tags[tag.UUID] = tag.Title
			}
		}
		seen := map[string]bool{}
		for _, o := range items {
			if o.ProjectID == "" || seen[o.ProjectID] {
				continue
			}
			seen[o.ProjectID] = true
			p, err := r.mirror.Task(o.ProjectID)
			if err != nil {
				return err
			}
			if p == nil {
				continue
			}
			if p.Type == things.TaskTypeProject && len(p.Title) <= maxRelatedTitleBytes {
				n.projects[p.UUID] = p.Title
			}
			if p.Type == things.TaskTypeTask {
				n.parents[p.UUID] = true
			}
		}
	}
	for i := range items {
		n.apply(&items[i].taskOutput)
	}
	return nil
}

func (n taskNames) load(ctx context.Context, db pageDB, items []taskSummaryOutput) error {
	refs := map[string]bool{}
	for _, o := range items {
		refs[o.ProjectID] = true
		refs[o.AreaID] = true
		for _, id := range o.Tags {
			refs[id] = true
		}
	}
	delete(refs, "")
	if len(refs) == 0 {
		return nil
	}
	keys, err := json.Marshal(refs)
	if err != nil {
		return err
	}
	rows, err := db.QueryContext(ctx, `WITH ids AS (SELECT key AS id FROM json_each(?))
 SELECT t.type,t.uuid,CASE WHEN t.type=1 AND octet_length(t.title)<=? THEN t.title ELSE '' END
 FROM ids JOIN tasks t ON t.uuid=id WHERE t.deleted=0 AND t.type IN (0,1)
 UNION ALL SELECT 2,a.uuid,a.title FROM ids JOIN areas a ON a.uuid=id WHERE a.deleted=0 AND octet_length(a.title)<=?
 UNION ALL SELECT 3,g.uuid,g.title FROM ids JOIN tags g ON g.uuid=id WHERE g.deleted=0 AND octet_length(g.title)<=?`, string(keys), maxRelatedTitleBytes, maxRelatedTitleBytes, maxRelatedTitleBytes)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var kind int
		var id, title string
		if err := rows.Scan(&kind, &id, &title); err != nil {
			return err
		}
		switch kind {
		case 0:
			n.parents[id] = true
		case 1:
			n.projects[id] = title
		case 2:
			n.areas[id] = title
		case 3:
			n.tags[id] = title
		}
	}
	return rows.Err()
}
