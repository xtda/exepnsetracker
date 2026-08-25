package web

import (
	"fmt"
	"io"
	"net/http"

	"github.com/andrew/dulcecontrol/internal/importer"
	"github.com/andrew/dulcecontrol/internal/web/templates"
)

func (s *Server) importsPage(w http.ResponseWriter, r *http.Request) {
	runs, err := s.imports.Runs(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, templates.ImportsPage(templates.ImportsView{Meta: s.meta(r.Context(), "Importar Excel", "settings", r.URL.Query().Get("ok")), Runs: runs}))
}

func (s *Server) previewImport(w http.ResponseWriter, r *http.Request) {
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, header, err := r.FormFile("workbook")
	if err != nil {
		s.renderImportError(w, r, fmt.Errorf("selecciona un archivo .xlsx"))
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, importer.MaxUploadBytes+1))
	if err != nil {
		s.renderImportError(w, r, fmt.Errorf("leer archivo: %w", err))
		return
	}
	if len(data) > importer.MaxUploadBytes {
		s.renderImportError(w, r, fmt.Errorf("el archivo supera el límite de 10 MB"))
		return
	}
	p, _ := r.Context().Value(principalKey).(principal)
	run, err := s.imports.Preview(r.Context(), header.Filename, data, p.User.ID)
	if err != nil {
		s.renderImportError(w, r, err)
		return
	}
	s.redirect(w, r, fmt.Sprintf("/imports/%d", run.ID))
}

func (s *Server) renderImportError(w http.ResponseWriter, r *http.Request, err error) {
	runs, _ := s.imports.Runs(r.Context())
	s.renderStatus(w, r, http.StatusUnprocessableEntity, templates.ImportsPage(templates.ImportsView{Meta: s.meta(r.Context(), "Importar Excel", "settings", ""), Runs: runs, Error: validationMessage(err)}))
}

func (s *Server) importDetail(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	run, err := s.imports.Run(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, templates.ImportDetail(templates.ImportsView{Meta: s.meta(r.Context(), "Vista previa de importación", "settings", r.URL.Query().Get("ok")), Run: run}))
}

func (s *Server) commitImport(w http.ResponseWriter, r *http.Request) {
	id, err := routeID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := s.imports.Commit(r.Context(), id); err != nil {
		run, _ := s.imports.Run(r.Context(), id)
		s.renderStatus(w, r, http.StatusUnprocessableEntity, templates.ImportDetail(templates.ImportsView{Meta: s.meta(r.Context(), "Vista previa de importación", "settings", ""), Run: run, Error: validationMessage(err)}))
		return
	}
	s.redirect(w, r, fmt.Sprintf("/imports/%d?ok=Datos+importados+correctamente", id))
}
