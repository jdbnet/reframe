import { Kind, Preset, Profile } from './types';

export const KINDS: { kind: Kind; label: string; icon: string }[] = [
  { kind: 'image', label: 'Images', icon: 'lucideImage' },
  { kind: 'audio', label: 'Audio', icon: 'lucideMusic' },
  { kind: 'video', label: 'Video', icon: 'lucideFilm' },
];

export function defaultProfile(): Profile {
  return {
    image: { enabled: false, format: 'webp', width: 0, height: 0, fitMode: 'fit', preserveAspect: true, quality: 85, skipMatching: true, removeLocation: false },
    audio: { enabled: false, codec: 'libmp3lame', bitrate: '320k', container: 'mp3', skipMatching: true, keepOriginalIfLarger: false, loudness: false, channels: 0, trimStart: '', trimEnd: '' },
    video: {
      enabled: false, videoCodec: 'libx265', audioCodec: 'copy', resolution: '', crf: '22', preset: 'medium', tune: '', profile: '',
      container: 'mkv', keepExtraStreams: true, skipMatching: true, keepOriginalIfLarger: false,
      hardware: '', targetQuality: 0, audioLanguages: '', subtitleLanguages: '', hdr: '', deinterlace: false, cropBars: false, fps: 0,
      loudness: false, trimStart: '', trimEnd: '',
    },
  };
}

/** "3 videos", "1 picture" and so on. */
export function countOf(kind: Kind, n: number): string {
  const [one, many] = { video: ['video', 'videos'], image: ['picture', 'pictures'], audio: ['audio file', 'audio files'] }[kind];
  return `${n.toLocaleString('en-GB')} ${n === 1 ? one : many}`;
}

export const AUDIO_CODECS = [
  { value: 'libmp3lame', label: 'MP3', container: 'mp3', bitrate: '320k' },
  { value: 'aac', label: 'AAC', container: 'm4a', bitrate: '192k' },
  { value: 'libopus', label: 'Opus', container: 'opus', bitrate: '128k' },
  { value: 'libvorbis', label: 'Vorbis', container: 'ogg', bitrate: '192k' },
  { value: 'flac', label: 'FLAC (lossless)', container: 'flac', bitrate: '' },
  { value: 'pcm_s16le', label: 'WAV (uncompressed)', container: 'wav', bitrate: '' },
];

export const PRESETS = ['ultrafast', 'superfast', 'veryfast', 'faster', 'fast', 'medium', 'slow', 'slower', 'veryslow'];
/** SVT-AV1 numbers its presets; lower is slower and smaller. */
export const AV1_PRESETS = ['12', '10', '8', '6', '4', '2'];

const EXTENSIONS: Record<Kind, string> = {
  image: 'jpg jpeg png gif webp bmp ico heic heif avif',
  audio: 'mp3 m4a aac flac wav ogg opus wma aiff aif',
  video: 'mkv mp4 avi mov webm m4v ts wmv flv mpeg mpg m2ts',
};

/** A guess from the name, for files the listing has not described. Empty when unknown. */
export function kindOf(name: string): Kind | '' {
  const ext = name.slice(name.lastIndexOf('.') + 1).toLowerCase();
  return KINDS.find((k) => EXTENSIONS[k.kind].split(' ').includes(ext))?.kind ?? '';
}

/** The presets that apply to each type. */
export function recipesFor(presets: Preset[]): Record<Kind, Preset[]> {
  const of = (kind: Kind) => presets.filter((p) => p.profile[kind].enabled);
  return { video: of('video'), image: of('image'), audio: of('audio') };
}

/** The preset whose settings for this type are exactly the ones in use, if any. */
export function matching(recipes: Preset[], kind: Kind, profile: Profile): Preset | undefined {
  const current = profile[kind] as unknown as Record<string, unknown>;
  return recipes.find((r) => Object.entries(r.profile[kind]).every(([key, value]) => key === 'enabled' || current[key] === value));
}
