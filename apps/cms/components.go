package cms

import (
	"net/http"

	"github.com/iotames/easyadmin/infra/apperror"
	"github.com/iotames/easyadmin/infra/httpapi"
	"github.com/iotames/sitecreator/lib/rendering"
)

func (m *Module) handleListComponents(w http.ResponseWriter, r *http.Request) {
	httpapi.WriteOK(w, r, m.components.Catalog())
}

func (m *Module) validatePageComposition(route string, document *rendering.PageContent) error {
	if document == nil || document.Composition == nil {
		return nil
	}
	if document.Composition.PageKey == "" {
		document.Composition.PageKey = rendering.NormalizeRoute(route)
	}
	if err := m.components.ValidateComposition(*document.Composition); err != nil {
		return apperror.Validation(map[string][]string{"composition": {err.Error()}})
	}
	return nil
}
