import {
  AudioWaveform,
  Brain,
  Car,
  Cherry,
  Clapperboard,
  CloudMoon,
  Coffee,
  Cpu,
  Disc3,
  Drum,
  Dumbbell,
  Flame,
  Gamepad2,
  Gem,
  Guitar,
  HandHeart,
  Heart,
  Leaf,
  Mic,
  MicVocal,
  Moon,
  Music4,
  Navigation,
  Palmtree,
  PartyPopper,
  Piano,
  Skull,
  Sparkles,
  Speaker,
  Star,
  Sun,
  Trees,
  Waves,
  Zap,
} from '@lucide/vue'
import type { Component } from 'vue'
import type { MessageKey } from '~/locales/en'

export interface Genre {
  id: string
  label: MessageKey
  query: string
  icon: Component
  hue: number
}

export const GENRES: readonly Genre[] = [
  { id: 'pop', label: 'genre.pop', query: 'pop hits', icon: Sparkles, hue: 350 },
  { id: 'hiphop', label: 'genre.hiphop', query: 'hip hop', icon: Mic, hue: 45 },
  { id: 'rusrap', label: 'genre.rusrap', query: 'русский рэп', icon: MicVocal, hue: 255 },
  { id: 'rock', label: 'genre.rock', query: 'rock classics', icon: Guitar, hue: 25 },
  { id: 'indie', label: 'genre.indie', query: 'indie', icon: Leaf, hue: 150 },
  { id: 'alternative', label: 'genre.alternative', query: 'alternative rock', icon: Zap, hue: 300 },
  { id: 'metal', label: 'genre.metal', query: 'metal', icon: Skull, hue: 15 },
  { id: 'punk', label: 'genre.punk', query: 'punk rock', icon: Flame, hue: 5 },
  { id: 'electronic', label: 'genre.electronic', query: 'electronic dance', icon: AudioWaveform, hue: 200 },
  { id: 'hardstyle', label: 'genre.hardstyle', query: 'hardstyle', icon: Speaker, hue: 35 },
  { id: 'phonk', label: 'genre.phonk', query: 'phonk', icon: Car, hue: 290 },
  { id: 'breakcore', label: 'genre.breakcore', query: 'breakcore', icon: Cpu, hue: 325 },
  { id: 'ambient', label: 'genre.ambient', query: 'ambient', icon: CloudMoon, hue: 230 },
  { id: 'rnb', label: 'genre.rnb', query: 'r&b', icon: Gem, hue: 310 },
  { id: 'soul', label: 'genre.soul', query: 'soul classics', icon: HandHeart, hue: 55 },
  { id: 'funk', label: 'genre.funk', query: 'funk', icon: Disc3, hue: 75 },
  { id: 'jazz', label: 'genre.jazz', query: 'jazz', icon: Piano, hue: 240 },
  { id: 'blues', label: 'genre.blues', query: 'blues', icon: Guitar, hue: 265 },
  { id: 'classical', label: 'genre.classical', query: 'classical music', icon: Music4, hue: 95 },
  { id: 'folk', label: 'genre.folk', query: 'acoustic folk', icon: Trees, hue: 130 },
  { id: 'country', label: 'genre.country', query: 'country hits', icon: Sun, hue: 65 },
  { id: 'latin', label: 'genre.latin', query: 'latin hits', icon: Palmtree, hue: 20 },
  { id: 'reggae', label: 'genre.reggae', query: 'reggae', icon: Waves, hue: 160 },
  { id: 'afro', label: 'genre.afro', query: 'afrobeats', icon: Drum, hue: 85 },
  { id: 'kpop', label: 'genre.kpop', query: 'k-pop', icon: Star, hue: 340 },
  { id: 'anime', label: 'genre.anime', query: 'anime openings', icon: Cherry, hue: 355 },
  { id: 'gaming', label: 'genre.gaming', query: 'gaming music', icon: Gamepad2, hue: 280 },
  { id: 'film', label: 'genre.film', query: 'movie soundtracks', icon: Clapperboard, hue: 10 },
  { id: 'chill', label: 'genre.chill', query: 'chill vibes', icon: Coffee, hue: 185 },
  { id: 'focus', label: 'genre.focus', query: 'deep focus', icon: Brain, hue: 215 },
  { id: 'sleep', label: 'genre.sleep', query: 'sleep', icon: Moon, hue: 270 },
  { id: 'workout', label: 'genre.workout', query: 'workout', icon: Dumbbell, hue: 40 },
  { id: 'party', label: 'genre.party', query: 'party hits', icon: PartyPopper, hue: 320 },
  { id: 'love', label: 'genre.love', query: 'love songs', icon: Heart, hue: 0 },
  { id: 'drive', label: 'genre.drive', query: 'road trip', icon: Navigation, hue: 175 },
] as const

export function findGenre(id: string): Genre | undefined {
  return GENRES.find((genre) => genre.id === id)
}

export function genreColor(genre: Genre): string {
  return `oklch(0.46 0.12 ${genre.hue})`
}
