// Runs inside music.apple.com. Play and skip promises can stay pending forever,
// so nothing awaits them: the Go side polls state() instead.
window.appleamp ??= (() => {
  const kit = () => MusicKit.getInstance();
  let problem = '';
  const watch = (promise) => promise?.catch?.((e) => { problem = String(e?.message ?? e); });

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
      node.fftSize = 1024;
      context.createMediaElementSource(audio).connect(node).connect(context.destination);
      taps.set(audio, node);
    }
    if (context.state === 'suspended') watch(context.resume());
    return taps.get(audio);
  };

  return {
    async albums() {
      const size = 100;
      const load = (offset) => get('/v1/me/library/albums', { limit: size, offset, extend: 'inFavorites' });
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
      return {
        total: first.meta?.total ?? 0,
        albums: pages.flatMap((page) => page.data ?? []).map((x) => ({
          id: x.id, title: x.attributes?.name ?? '', artist: x.attributes?.artistName ?? '',
          tracks: x.attributes?.trackCount ?? 0, favorite: x.attributes?.inFavorites === true,
        })),
      };
    },

    play(id) {
      problem = '';
      kit().shuffleMode = 0;
      watch(kit().setQueue({ album: id, startPlaying: true }));
    },
    next() { watch(kit().skipToNextItem()); },
    stop() { watch(kit().stop()); },

    state() {
      const { nowPlayingItem: item, queue } = kit();
      return {
        problem, playing: kit().playbackState === 2, position: kit().currentPlaybackTime ?? 0,
        title: item?.attributes?.name ?? '', index: queue?.position ?? -1, visible: document.visibilityState === 'visible',
        queue: (queue?.items ?? []).map((x) => x.attributes?.name ?? ''),
      };
    },

    spectrum() {
      const node = analyser();
      if (!node) return { found: false, peak: 0, loudestHz: 0 };
      const samples = new Float32Array(node.fftSize), bins = new Uint8Array(node.frequencyBinCount);
      node.getFloatTimeDomainData(samples);
      node.getByteFrequencyData(bins);
      const loudest = bins.indexOf(Math.max(...bins));
      return {
        found: true, peak: Math.max(...samples.map(Math.abs)),
        loudestHz: Math.round(loudest * context.sampleRate / node.fftSize),
      };
    },
  };
})();
