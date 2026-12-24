import type { Track } from '~/bindings/spotygo/internal/domain/models'

const PLAYLIST_LINK = /(?:open\.spotify\.com\/(?:intl-[a-z-]+\/)?playlist\/|spotify:playlist:)([A-Za-z0-9]{22})(?![A-Za-z0-9])/

export function playlistUriFromLink(text: string): string {
  const id = PLAYLIST_LINK.exec(text)?.[1]
  return id ? `spotify:playlist:${id}` : ''
}

export function trackShareUrl(track: Track): string {
  const id = track.id || track.uri.split(':')[2]
  return id ? `https://open.spotify.com/track/${id}` : ''
}
