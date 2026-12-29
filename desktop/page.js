// Runs inside music.apple.com. MusicKit promises can stay pending forever, so
// nothing awaits an action: the Go side polls state() instead.
window.appleamp ??= (() => {
  const kit = () => MusicKit.getInstance();
  let problem = '';
  const watch = (promise) => {
    promise?.catch?.((e) => {
      // A quick second click interrupts the first one. That is not a failure.
      if (e?.name !== 'AbortError') problem = String(e?.message ?? e);
    });
  };

  const get = async (path, params) => {
    const answer = await kit().api.music(path, params);
    const failure = answer?.data?.errors?.[0];
    if (failure) throw new Error(failure.detail ?? failure.title);
    return answer.data;
  };

  // Each audio element accepts one source node, and MusicKit may swap elements.
  const taps = new WeakMap();
  let context;
  const analyser = () => {
    const audio = document.querySelector('audio');
    if (!audio) return null;
    if (!taps.has(audio)) {
      context ??= new AudioContext();
      const node = context.createAnalyser();
      node.fftSize = 2048;
      node.smoothingTimeConstant = 0;
      context.createMediaElementSource(audio).connect(node).connect(context.destination);
      taps.set(audio, node);
    }
    if (context.state === 'suspended') watch(context.resume());
    return taps.get(audio);
  };

  const BARS = 19, HEIGHT = 16, WAVE = 76;
  const edge = (bar) => 50 * (16000 / 50) ** (bar / BARS);

  const all = async (path, params) => {
    const size = 100;
    const load = (offset) => get(path, { limit: size, offset, ...params });
    const first = await load(0);
    const pages = [first];
    const offsets = [];
    for (let offset = size; offset < (first.meta?.total ?? 0); offset += size) offsets.push(offset);
    // A few at a time, so Apple does not throttle us.
    const worker = async () => {
      while (offsets.length) {
        const offset = offsets.shift();
        pages[offset / size] = await load(offset);
      }
    };
    await Promise.all(Array.from({ length: 5 }, worker));
    return pages.flatMap((page) => page.data ?? []);
  };

  // The queue can be long, so state() only sends a number that changes with it.
  let version = 0, known = '';
  const queueVersion = () => {
    const ids = (kit().queue?.items ?? []).map((item) => item.id).join();
    if (ids !== known) {
      known = ids;
      // A page reload starts over, and must not repeat an old number.
      version = Math.max(version + 1, Date.now());
    }
    return version;
  };

  return {
    async albums() {
      return (await all('/v1/me/library/albums', { extend: 'inFavorites' })).map((x) => ({
        id: x.id, title: x.attributes?.name ?? '', artist: x.attributes?.artistName ?? '',
        favorite: x.attributes?.inFavorites === true,
      }));
    },
    async playlists() {
      return (await all('/v1/me/library/playlists')).map((x) => ({ id: x.id, title: x.attributes?.name ?? '' }));
    },
    queue() {
      return (kit().queue?.items ?? []).map(({ attributes: a }) => ({
        title: a?.name ?? '', artist: a?.artistName ?? '', seconds: (a?.durationInMillis ?? 0) / 1000,
      }));
    },

    // Winamp stops at the end of the list. Apple would go on with similar songs.
    prepare() { kit().autoplayEnabled = false; },
    playAlbum(id) { watch(kit().setQueue({ album: id, startPlaying: true })); },
    playPlaylist(id) { watch(kit().setQueue({ playlist: id, startPlaying: true })); },
    jump(index) { watch(kit().changeToMediaAtIndex(index)); },
    play() { watch(kit().play()); },
    pause() { watch(kit().pause()); },
    stop() { watch(kit().stop()); },
    next() { watch(kit().skipToNextItem()); },
    previous() { watch(kit().skipToPreviousItem()); },
    seek(seconds) { watch(kit().seekToTime(seconds)); },
    volume(percent) { kit().volume = percent / 100; },
    shuffle(on) { kit().shuffleMode = on ? 1 : 0; },
    repeat(mode) { kit().repeatMode = mode; },

    state() {
      const music = kit();
      const { nowPlayingItem: item, queue, playbackState } = music;
      const queued = queue?.items?.[queue.position];
      const now = problem;
      problem = '';
      return {
        authorized: music.isAuthorized === true,
        problem: now,
        // playing, seeking / paused. Everything else shows as stopped.
        state: [2, 6].includes(playbackState) ? 'playing' : playbackState === 3 ? 'paused' : 'stopped',
        // loading, waiting, stalled, or the queue moved before the song did.
        loading: [1, 8, 9].includes(playbackState) || (playbackState === 2 && !!queued && queued.id !== item?.id),
        queued: queue?.items?.length ?? 0, index: queue?.position ?? -1, version: queueVersion(),
        title: item?.attributes?.name ?? '', artist: item?.attributes?.artistName ?? '',
        position: music.currentPlaybackTime || 0, duration: music.currentPlaybackDuration || 0,
        volume: Math.round((music.volume ?? 1) * 100),
        shuffle: music.shuffleMode === 1, repeat: music.repeatMode ?? 0, bitrate: music.bitrate ?? 0,
      };
    },

    // Bar heights from 0 to 16, and one sample for each pixel of the oscilloscope.
    sound() {
      const node = analyser();
      if (!node) return { bars: [], wave: [] };
      const levels = new Float32Array(node.frequencyBinCount), samples = new Float32Array(node.fftSize);
      node.getFloatFrequencyData(levels);
      node.getFloatTimeDomainData(samples);
      const width = context.sampleRate / node.fftSize;
      const bars = Array.from({ length: BARS }, (_, bar) => {
        const low = Math.max(1, Math.floor(edge(bar) / width));
        const high = Math.max(low + 1, Math.floor(edge(bar + 1) / width));
        const loudest = Math.max(...levels.subarray(low, high));
        // The browser reports a full-scale tone as about -13.5 dB. Show the 50 dB below -23.5.
        return Math.round(Math.min(Math.max((loudest + 73.5) / 50, 0), 1) * HEIGHT * 10) / 10;
      });
      const wave = Array.from({ length: WAVE }, (_, x) => Math.round(samples[x * 8] * 100) / 100);
      return { bars, wave };
    },
  };
})();
