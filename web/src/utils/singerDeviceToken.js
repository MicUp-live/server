const SINGER_DEVICE_TOKEN_KEY = 'micup_singer_device_token'

export function getSingerDeviceToken() {
    try {
        return localStorage.getItem(SINGER_DEVICE_TOKEN_KEY) || ''
    } catch {
        return ''
    }
}

export function setSingerDeviceToken(token) {
    if (!token) return
    try {
        localStorage.setItem(SINGER_DEVICE_TOKEN_KEY, token)
    } catch {
        // Ignore storage errors (private browsing / quota)
    }
}

export function buildSingerDeviceHeaders(token = getSingerDeviceToken()) {
    return token ? { 'X-Singer-Device': token } : undefined
}
