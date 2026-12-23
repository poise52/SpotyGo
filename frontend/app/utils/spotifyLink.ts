const PLAYLIST_LINK = /(?:open\.spotify\.com\/(?:intl-[a-z-]+\/)?playlist\/|spotify:playlist:)([A-Za-z0-9]{22})(?![A-Za-z0-9])/

export function playlistUriFromLink(text: string): string {
  const id = PLAYLIST_LINK.exec(text)?.[1]
  return id ? `spotify:playlist:${id}` : ''
}
