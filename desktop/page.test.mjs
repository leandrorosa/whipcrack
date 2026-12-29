import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import vm from 'node:vm';

const code = readFileSync(new URL('page.js', import.meta.url), 'utf8');

function world() {
  const audios = [{ paused: true }, { paused: false }];
  const nodes = [];
  const albums = Array.from({ length: 230 }, (_, i) => ({
    id: `l.${i}`, attributes: { name: `Album ${i}`, artistName: 'X', inFavorites: i === 120 },
  }));
  const never = () => new Promise(() => {});
  const kit = {
    isAuthorized: true, playbackState: 0, volume: 0.5, shuffleMode: 0, repeatMode: 0, queue: null,
    api: { music: async (path, { offset }) => (path.endsWith('playlists')
      ? { data: { data: [{ id: 'p.1', attributes: { name: 'Road trip' } }], meta: { total: 1 } } }
      : { data: { data: albums.slice(offset, offset + 100), meta: { total: 230 } } }) },
    setQueue({ album }) {
      if (album === 'bad') return Promise.reject(new Error('not available'));
      if (album === 'busy') return Promise.reject(Object.assign(new Error('x'), { name: 'AbortError' }));
      kit.queue = { position: 0, items: [{ id: 'a', attributes: { name: 'A', artistName: 'X', durationInMillis: 61000 } }, { id: 'b' }] };
      kit.nowPlayingItem = kit.queue.items[0];
      kit.playbackState = 2;
      return never();
    },
    skipToNextItem() { kit.queue.position++; return never(); },
  };
  class AudioContext {
    sampleRate = 48000;
    destination = {};
    currentTime = 0;
    node(kind, more = {}) {
      const param = () => ({ value: 0, setTargetAtTime(value) { this.value = value; } });
      const made = { kind, gain: param(), frequency: param(), Q: param(), connect: (x) => x, ...more };
      nodes.push(made);
      return made;
    }
    createGain() { return this.node('gain'); }
    createBiquadFilter() { return this.node('band'); }
    createChannelSplitter() { return this.node('split'); }
    createChannelMerger() { return this.node('merge'); }
    createAnalyser() {
      return {
        get frequencyBinCount() { return this.fftSize / 2; },
        connect: (x) => x,
        getFloatFrequencyData: (a) => { a.fill(-Infinity); a[43] = -13.5; },
        getFloatTimeDomainData: (a) => a.fill(0.25),
      };
    }
    createMediaElementSource(element) {
      assert(!element.used, 'one source for each element');
      element.used = true;
      return { connect: (x) => x };
    }
  }
  const page = vm.createContext({ MusicKit: { getInstance: () => kit }, document: { querySelectorAll: () => audios }, AudioContext });
  page.window = page;
  const call = async (f) => JSON.parse(await vm.runInContext(`${code}\n(async () => JSON.stringify(await whipcrack.${f} ?? null))()`, page));
  return { kit, call, nodes };
}

test('albums arrive complete and in order', async () => {
  const albums = await world().call('albums()');
  assert.deepEqual(albums.map((a) => a.id), Array.from({ length: 230 }, (_, i) => `l.${i}`));
  assert.deepEqual(albums.filter((a) => a.favorite).map((a) => a.id), ['l.120']);
});

test('state follows the player', async () => {
  const { kit, call } = world();
  assert.equal((await call('state()')).state, 'stopped');
  await call('playAlbum("l.1")');
  assert.equal((await call('state()')).loading, false);
  await call('next()');
  assert.equal((await call('state()')).loading, true, 'loading until the song follows the queue');
  kit.nowPlayingItem = kit.queue.items[1];
  assert.equal((await call('state()')).loading, false);
  kit.playbackState = 3;
  assert.equal((await call('state()')).state, 'paused');
});

test('playlists arrive', async () => {
  assert.deepEqual(await world().call('playlists()'), [{ id: 'p.1', title: 'Road trip' }]);
});

test('the queue version changes only with the queue', async () => {
  const { kit, call } = world();
  assert.equal((await call('state()')).version, 0);
  await call('playAlbum("l.1")');
  const { version, index } = await call('state()');
  assert.ok(version > 0);
  assert.equal(index, 0);
  assert.equal((await call('state()')).version, version);
  assert.deepEqual(await call('queue()'), [{ title: 'A', artist: 'X', seconds: 61 }, { title: '', artist: '', seconds: 0 }]);
  kit.queue.items.reverse();
  assert.ok((await call('state()')).version > version);
});

test('a problem shows once, and an interrupted click is no problem', async () => {
  const { call } = world();
  await call('playAlbum("busy")');
  assert.equal((await call('state()')).problem, '');
  await call('playAlbum("bad")');
  assert.equal((await call('state()')).problem, 'not available');
  assert.equal((await call('state()')).problem, '');
});

test('a 1 kHz tone lights one bar', async () => {
  const { call } = world();
  await call('sound()');
  const { bars, wave } = await call('sound()');
  assert.equal(bars.length, 19);
  assert.deepEqual(bars.map((b, i) => (b ? i : -1)).filter((i) => i >= 0), [9]);
  assert.equal(bars[9], 16);
  assert.equal(wave.length, 76);
});

test('the tone reaches every audio element, old and new', async () => {
  const { call, nodes } = world();
  await call('tone([-6,12,0,0,0,0,0,0,0,0,3], 50)');
  await call('sound()');
  const values = (kind) => nodes.filter((n) => n.kind === kind).map((n) => Math.round(n.gain.value * 100) / 100);
  assert.deepEqual(values('gain'), [0.5, 0.5, 1, 0.5, 0.5, 1], 'preamp, left and right of two elements');
  assert.deepEqual(values('band'), [12, 0, 0, 0, 0, 0, 0, 0, 0, 3, 12, 0, 0, 0, 0, 0, 0, 0, 0, 3]);
  await call('tone([0,0,0,0,0,0,0,0,0,0,0], -100)');
  assert.deepEqual(values('gain'), [1, 1, 0, 1, 1, 0]);
  assert.deepEqual(new Set(values('band')), new Set([0]));
});
