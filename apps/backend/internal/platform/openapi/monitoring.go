package openapi

// enrichMonitoringOperations adds what the route list cannot say: the request
// bodies of the heartbeat, monitoring and account endpoints.
func enrichMonitoringOperations(paths map[string]interface{}) {
	type object = map[string]interface{}

	body := func(path, method, summary, description string, required []string, properties object) {
		item, ok := paths[path].(object)
		if !ok {
			return
		}
		op, ok := item[method].(object)
		if !ok {
			return
		}
		schema := object{"type": "object", "properties": properties}
		if len(required) > 0 {
			schema["required"] = required
		}
		op["summary"] = summary
		op["description"] = description
		op["requestBody"] = object{
			"required": len(required) > 0,
			"content":  object{"application/json": object{"schema": schema}},
		}
	}
	text := object{"type": "string"}

	body("/api/v1/sessions/{id}/heartbeat", "post", "Report that the exam room is connected",
		"Keeps a student's clock running. A gap longer than the server's threshold pauses the clock, up to the exam's allowance.",
		nil, object{
			"clientId": object{"type": "string", "maxLength": 64, "description": "Identifies the browser tab; keep it across reloads."},
			"signals": object{"type": "array", "maxItems": 20, "items": object{
				"type": "string", "enum": []string{"tab_hidden", "tab_visible", "online", "offline"}}},
		})
	body("/api/v1/exams/{exam_id}/proctors", "post", "Assign a proctor to an exam",
		"Exam owner or administrator. The account must have the PROCTOR role.",
		[]string{"email"}, object{"email": object{"type": "string", "format": "email"}})
	body("/api/v1/monitoring/sessions/{id}/extra-time", "post", "Add time to a running session",
		"Audited. Repeating a requestId adds no more time. A session whose time has run out is not revived.",
		[]string{"minutes", "reason", "requestId"}, object{
			"minutes":   object{"type": "integer", "minimum": 1},
			"reason":    object{"type": "string", "minLength": 3, "maxLength": 500},
			"requestId": object{"type": "string", "format": "uuid"},
		})
	body("/api/v1/monitoring/alerts/{id}/acknowledge", "post", "Acknowledge an alert", "Optionally with a note.",
		nil, object{"note": object{"type": "string", "maxLength": 500}})
	body("/api/v1/admin/users", "post", "Create an account with any role",
		"Administrator only. The only way to create a PROCTOR or ADMIN account.",
		[]string{"email", "password", "firstName", "lastName", "role"}, object{
			"email": object{"type": "string", "format": "email"}, "password": object{"type": "string", "minLength": 8},
			"firstName": text, "lastName": text, "rollNo": text,
			"role": object{"type": "string", "enum": []string{"STUDENT", "TEACHER", "PROCTOR", "ADMIN"}},
		})
}
