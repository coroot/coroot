package overview

import (
	"context"
	"slices"

	"github.com/coroot/coroot/datasource"
	"github.com/coroot/coroot/db"
	"github.com/coroot/coroot/model"
)

type Overview struct {
	Applications []*ApplicationStatus        `json:"applications"`
	Map          []*Application              `json:"map"`
	Nodes        []Node                      `json:"nodes"`
	Deployments  []*Deployment               `json:"deployments"`
	Traces       *Traces                     `json:"traces"`
	Logs         *Logs                       `json:"logs"`
	Costs        *Costs                      `json:"costs"`
	Risks        []*Risk                     `json:"risks"`
	FluxCD       []*FluxCDResource           `json:"fluxcd"`
	ArgoCD       []*ArgoCDResource           `json:"argocd"`
	Categories   []model.ApplicationCategory `json:"categories"`
}

func Render(ctx context.Context, chs datasource.Readers, project *db.Project, w *model.World, view, query string) *Overview {
	v := &Overview{}
	for name := range project.Settings.ApplicationCategorySettings {
		if !name.Default() {
			v.Categories = append(v.Categories, name)
		}
	}
	slices.Sort(v.Categories)

	switch view {
	case "applications":
		v.Applications = renderApplications(w)
	case "map":
		v.Map = renderServiceMap(w)
	case "nodes":
		v.Nodes = RenderNodes(w, project)
	case "deployments":
		v.Deployments = renderDeployments(w)
	case "traces":
		v.Traces = RenderTraces(ctx, chs, w, query, false)
		// The web view uses Count for its percentage bars. Keep the shared result in spans.
		if v.Traces.TotalErrors > 0 {
			for i := range v.Traces.Errors {
				v.Traces.Errors[i].Count /= v.Traces.TotalErrors
			}
		}
	case "logs":
		v.Logs = renderLogs(ctx, chs, w, query)
	case "costs":
		v.Costs = renderCosts(w)
	case "risks":
		v.Risks = renderRisks(w)
	case "fluxcd":
		v.FluxCD = renderFluxCD(w)
	case "argocd":
		v.ArgoCD = renderArgoCD(w)
	}
	return v
}
