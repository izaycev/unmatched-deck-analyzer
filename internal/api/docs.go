package api

import "net/http"

func (s *Server) openAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(openAPISpec))
}

func (s *Server) swagger(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`<!doctype html><html><head><meta charset="utf-8"><title>Unmatched Deck Analyzer API</title><link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css"></head><body><div id="swagger-ui"></div><script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script><script>SwaggerUIBundle({url:'/openapi.yaml',dom_id:'#swagger-ui'});</script></body></html>`))
}

const openAPISpec = `openapi: 3.0.3
info:
  title: Unmatched Deck Analyzer API
  version: 1.0.0
servers:
  - url: /
paths:
  /healthz:
    get:
      responses:
        '200': {description: Application is healthy}
  /readyz:
    get:
      responses:
        '200': {description: PostgreSQL is ready}
        '503': {description: PostgreSQL is unavailable}
  /api/v1/decks:
    get:
      parameters:
        - {in: query, name: page, schema: {type: integer, minimum: 1, default: 1}}
        - {in: query, name: page_size, schema: {type: integer, minimum: 1, maximum: 200, default: 50}}
        - {in: query, name: source, schema: {type: string, enum: [fan, official]}}
        - {in: query, name: language, schema: {type: string}}
        - {in: query, name: search, schema: {type: string}}
        - {in: query, name: sort, schema: {type: string, enum: [likes, name, rating, strength, updated], default: likes}}
        - {in: query, name: order, schema: {type: string, enum: [asc, desc], default: desc}}
      responses:
        '200': {description: Deck list}
        '400': {description: Invalid parameters}
  /api/v1/decks/{id}:
    get:
      parameters:
        - {in: path, name: id, required: true, schema: {type: string}}
      responses:
        '200': {description: Deck information}
        '404': {description: Deck not found}
  /api/v1/decks/{id}/metrics:
    get:
      parameters:
        - {in: path, name: id, required: true, schema: {type: string}}
      responses:
        '200': {description: Deck metrics}
        '404': {description: Deck not found}
  /api/v1/rankings:
    get:
      parameters:
        - {in: query, name: page, schema: {type: integer, minimum: 1, default: 1}}
        - {in: query, name: page_size, schema: {type: integer, minimum: 1, maximum: 200, default: 50}}
        - {in: query, name: by, schema: {type: string, enum: [rating, strength, likes], default: rating}}
      responses:
        '200': {description: Deck rankings}
  /api/v1/statistics:
    get:
      responses:
        '200': {description: Aggregate statistics}
  /api/v1/jobs:
    get:
      responses:
        '200':
          description: Up to 20 jobs, active jobs first and newest first within each group
          content:
            application/json:
              schema:
                type: object
                required: [items]
                properties:
                  items:
                    type: array
                    items:
                      type: object
                      properties:
                        id: {type: string, format: uuid}
                        type: {type: string, enum: [analyze, crawl]}
                        status: {type: string, enum: [queued, running, succeeded, failed]}
                        progress: {type: integer}
                        attempts: {type: integer}
                        created_at: {type: string, format: date-time}
                        started_at: {type: string, format: date-time}
                        finished_at: {type: string, format: date-time}
                        error: {type: string}
        '500': {description: Could not read jobs}
    post:
      requestBody:
        required: true
        content:
          application/json:
            schema:
              type: object
              required: [type]
              properties:
                type: {type: string, enum: [analyze, crawl]}
      responses:
        '202': {description: Job queued}
        '400': {description: Invalid job type}
        '409': {description: Job runner unavailable or a job of this type is already active}
  /api/v1/jobs/{id}:
    get:
      parameters:
        - {in: path, name: id, required: true, schema: {type: string}}
      responses:
        '200': {description: Job status}
        '404': {description: Job not found}
`
