package app

import (
	"context"
	"strings"

	"github.com/F31/liteAIG/internal/kernel"
	"github.com/F31/liteAIG/internal/kernel/contracts"
	"github.com/F31/liteAIG/internal/kernel/interaction"
)

func (p *litePipeline) emitFileAccessEvent(ctx context.Context, req *kernel.RequestContext) {
	if p.events == nil || req == nil || req.Request == nil || req.Request.Kind != interaction.RequestFile || req.Request.File == nil {
		return
	}
	id, err := p.ids.New()
	if err != nil {
		return
	}
	operation := req.Request.File.Operation
	if operation == "" {
		operation = "content"
	}
	fileID := req.Request.File.ID
	if operation == "upload" && req.Response != nil && req.Response.File != nil && req.Response.File.ID != "" {
		fileID = req.Response.File.ID
	}
	_ = p.events.Emit(ctx, contracts.DomainEvent{
		ID:         id,
		Kind:       "file.access",
		OccurredAt: p.clock.Now(),
		TenantID:   req.TenantID(),
		ProjectID:  req.ProjectID(),
		RequestID:  req.RequestID,
		Attributes: map[string]string{
			"operation":     operation,
			"file_id":       fileID,
			"logical_model": req.Request.Model,
			"deployment_id": req.SelectedDeploymentID,
			"outcome":       "success",
		},
	})
}

func (p *litePipeline) emitDeploymentUnavailable(ctx context.Context, req *kernel.RequestContext, deploymentID, reason string) {
	if p == nil || p.events == nil || p.ids == nil || p.clock == nil {
		return
	}
	id, err := p.ids.New()
	if err != nil {
		return
	}
	_ = p.events.Emit(ctx, contracts.DomainEvent{
		ID: id, Kind: "deployment.unavailable", OccurredAt: p.clock.Now(),
		TenantID: req.TenantID(), ProjectID: req.ProjectID(), RequestID: req.RequestID,
		Attributes: map[string]string{"deployment_id": deploymentID, "reason": reason},
	})
}

func (p *litePipeline) emitParameterWarnings(ctx context.Context, req *kernel.RequestContext, warnings []interaction.ParameterWarning) {
	if p == nil || p.events == nil || p.ids == nil || p.clock == nil {
		return
	}
	names := make([]string, 0, len(warnings))
	for _, warning := range warnings {
		names = append(names, warning.Name+":"+warning.Code)
	}
	id, err := p.ids.New()
	if err != nil {
		return
	}
	_ = p.events.Emit(ctx, contracts.DomainEvent{
		ID: id, Kind: "parameter.compatibility", OccurredAt: p.clock.Now(),
		TenantID: req.TenantID(), ProjectID: req.ProjectID(), RequestID: req.RequestID,
		Attributes: map[string]string{"parameters": strings.Join(names, ",")},
	})
}
