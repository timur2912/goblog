package httpserver

import (
	"io"
	"net/http"
)

const openAPIPath = "gen/openapi/blog/v1/blog.swagger.json"

const swaggerHTML = `<!doctype html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Go Blog API</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css">
  <style>
    .user-id-bar {
      align-items: center;
      background: #1b1b1b;
      color: white;
      display: flex;
      font: 14px sans-serif;
      gap: 10px;
      padding: 12px 24px;
    }
    .user-id-bar input {
      border: 0;
      border-radius: 4px;
      padding: 7px 10px;
      width: 140px;
    }
  </style>
</head>
<body>
  <label class="user-id-bar">
    X-User-ID
    <input id="user-id" type="number" min="1" value="42">
  </label>
  <div id="swagger-ui"></div>
  <script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
  <script>
    window.onload = function () {
      SwaggerUIBundle({
        url: "/openapi/blog.swagger.json",
        dom_id: "#swagger-ui",
        requestInterceptor: function (request) {
          const userID = document.getElementById("user-id").value.trim();
          if (userID) {
            request.headers["X-User-ID"] = userID;
          }
          return request;
        }
      });
    };
  </script>
</body>
</html>`

func newRouter(gateway, metricsHandler http.Handler) http.Handler {
	router := http.NewServeMux()

	router.Handle("/api/", gateway)
	router.Handle("/metrics", metricsHandler)
	router.HandleFunc("/openapi/blog.swagger.json", serveOpenAPI)
	router.HandleFunc("/swagger/", serveSwaggerUI)

	return router
}

func serveOpenAPI(writer http.ResponseWriter, request *http.Request) {
	http.ServeFile(writer, request, openAPIPath)
}

func serveSwaggerUI(writer http.ResponseWriter, request *http.Request) {
	if request.URL.Path != "/swagger/" {
		http.NotFound(writer, request)
		return
	}

	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(writer, swaggerHTML)
}
