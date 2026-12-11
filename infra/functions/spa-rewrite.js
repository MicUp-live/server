// CloudFront Function (cloudfront-js-2.0), viewer-request on the default (S3) behavior.
// Tested by infra/functions/spa-rewrite.test.mjs (mise run test:edge).

var HELP_ROOT = '/docs/help/';
// Prerendered public pages: build output lives at /home/index.html and /why/index.html.
var HOME_PAGE = '/home/index.html';
var WHY_PATH = '/why';
var WHY_PAGE = '/why/index.html';

function buildQuery(querystring) {
    var parts = [];
    for (var key in querystring) {
        var entry = querystring[key];
        var values = entry.multiValue
            ? entry.multiValue.map(function (item) { return item.value; })
            : [entry.value];
        for (var i = 0; i < values.length; i++) {
            parts.push(values[i] === '' ? key : key + '=' + values[i]);
        }
    }
    return parts.length ? '?' + parts.join('&') : '';
}

// Returns the canonical path when the requested one is an alias, else the input.
function canonicalPath(uri) {
    if (uri === '/index.html' || uri === HOME_PAGE) return '/';
    if (uri === WHY_PATH + '/' || uri === WHY_PAGE) return WHY_PATH;
    if (uri === HELP_ROOT + 'index.html') return HELP_ROOT;
    if (uri === '/docs' || uri === '/docs/' || uri === '/docs/help') return HELP_ROOT;
    return uri;
}

function redirect(location) {
    return {
        statusCode: 301,
        statusDescription: 'Moved Permanently',
        headers: {
            location: { value: location },
            'cache-control': { value: 'public, max-age=3600' }
        }
    };
}

function handler(event) {
    var request = event.request;
    var uri = request.uri;

    if (uri === '/api' || uri.indexOf('/api/') === 0) {
        return request;
    }

    var hostHeader = request.headers.host;
    var host = '';
    if (hostHeader && hostHeader.value) {
        host = hostHeader.value.toLowerCase();
    }
    var isWww = host.startsWith('www.');
    var target = canonicalPath(uri);

    if (isWww || target !== uri) {
        // One hop to the final URL; stay on the current host unless it is www.
        var origin = '';
        if (host) {
            origin = 'https://' + (isWww ? host.slice(4) : host);
        }
        return redirect(origin + target + buildQuery(request.querystring));
    }

    if (uri === HELP_ROOT) {
        request.uri = HELP_ROOT + 'index.html';
        return request;
    }

    if (uri === '/') {
        request.uri = HOME_PAGE;
        return request;
    }

    if (uri === WHY_PATH) {
        request.uri = WHY_PAGE;
        return request;
    }

    // Extensionless paths are client-side routes served by the SPA shell.
    var lastSegment = uri.slice(uri.lastIndexOf('/') + 1);
    if (!lastSegment.includes('.')) {
        request.uri = '/index.html';
    }

    return request;
}
