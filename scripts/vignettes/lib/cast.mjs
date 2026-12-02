/**
 * Shared character cast and realistic song fixtures for MicUp.live vignettes.
 * Inspired by classic protocol/security walkthrough guides (Trent, Alice, Bob, Charlie...).
 */

export const HOST_DISPLAY_NAME = 'KJ Trent'
export const SINGER_AUTH_DISPLAY_NAME = 'Alice'
export const DEFAULT_SONGBOOK_NAME = 'The Neon Lounge Songbook'
export const DEFAULT_VENUE = 'The Neon Lounge'
export const DEFAULT_SHOW_TITLE = 'Friday Night Karaoke'

export const CAST = {
  trent: {
    name: 'Trent',
    role: 'Host (KJ)',
    description: 'Runs the show, approves requests, manages rotation, and operates venue screens.',
  },
  alice: {
    name: 'Alice',
    role: 'Signed-In Singer',
    description: 'Regular singer with a saved MicUp account, cross-device favorites, and passkey.',
  },
  bob: {
    name: 'Bob',
    role: 'Guest Singer',
    description: 'Walk-in or guest singer joining via show code or songbook link without an account.',
  },
  charlie: {
    name: 'Charlie',
    role: 'Guest / Host',
    description: 'Fellow karaoke singer in multi-singer nights (and host in account export/deletion).',
  },
  dave: {
    name: 'Dave',
    role: 'Guest Singer',
    description: 'Singer participating in multi-singer queue rotation and reordering scenarios.',
  },
  eve: {
    name: 'Eve',
    role: 'Guest / Invitee',
    description: 'Singer in policy/rotation nights or invitee testing expired invitation links.',
  },
  frank: {
    name: 'Frank',
    role: 'Newcomer Singer',
    description: 'Latecomer joining an active Fair Priority rotation mid-evening.',
  },
  grace: {
    name: 'Grace',
    role: 'Newcomer Singer',
    description: 'Second newcomer arriving after Frank with equal initial priority.',
  },
  heidi: {
    name: 'Heidi',
    role: 'VIP / Weighted Singer',
    description: 'Singer given a private host rotation weight before submitting a request.',
  },
}

export function makeCast(keys) {
  return keys.map((entry) => {
    if (typeof entry === 'string') {
      const base = CAST[entry]
      if (!base) throw new Error(`Unknown cast key: ${entry}`)
      return { ...base }
    }
    const base = entry.key ? CAST[entry.key] : {}
    return {
      ...base,
      ...entry,
    }
  })
}

/**
 * 12 iconic karaoke songs whose titles have zero word overlap with SAMPLE_SONGS
 * in bootstrap.mjs so MiniSearch returns 0 catalog matches and offers Write-In.
 */
export const WRITE_IN_SONGS = [
  { title: 'Purple Rain', artist: 'Prince' },
  { title: 'Respect', artist: 'Aretha Franklin' },
  { title: 'Wonderwall', artist: 'Oasis' },
  { title: 'Valerie', artist: 'Amy Winehouse' },
  { title: 'September', artist: 'Earth, Wind & Fire' },
  { title: 'Piano Man', artist: 'Billy Joel' },
  { title: 'Superstition', artist: 'Stevie Wonder' },
  { title: 'Hallelujah', artist: 'Leonard Cohen' },
  { title: 'Billie Jean', artist: 'Michael Jackson' },
  { title: 'Careless Whisper', artist: 'George Michael' },
  { title: 'Chandelier', artist: 'Sia' },
  { title: 'Zombie', artist: 'The Cranberries' },
]
