// Kept out of swagger.html so the page's Content-Security-Policy needs no
// 'unsafe-inline' script source (infra/cloudfront.tf, swagger_csp).
window.addEventListener('load', function () {
  const SwaggerUIBundle = window.SwaggerUIBundle
  window.ui = SwaggerUIBundle({
    url: '/openapi.json',
    dom_id: '#swagger-ui',
    deepLinking: true,
    presets: [SwaggerUIBundle.presets.apis, SwaggerUIBundle.SwaggerUIStandalonePreset],
    layout: 'BaseLayout',
  })
})
