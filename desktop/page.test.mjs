import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import vm from 'node:vm';

const code = readFileSync(new URL('page.js', import.meta.url), 'utf8');

function world() {
  const audio = {};
  const albums = Array.from({ length: 230 }, (_, i) => ({
    id: `l.${i}`, attributes: { name: `Album ${i}`, artistName: 'X', inFavorites: i === 120 },
  }));
  const never = () => new Promise(() => {});
  const kit = {
    isAuthorized: true, playbackState: 0, volume: 0.5, shuffleMode: 0, repeatMode: 0, queue: null,
    api: { music: async (_, { offset }) => ({ data: { data: albums.slice(offset, offset + 100), meta: { total: 230 } } }) },
    setQueue({ album }) {
      if (album === 'bad') return Promise.reject(new Error('not available'));
      if (album === 'busy') return Promise.reject(Object.assign(new Error('x'), { name: 'AbortError' }));
      kit.queue = { position: 0, items: [{ id: 'a' }, { id: 'b' }] };
      kit.nowPlayingItem = kit.queue.items[0];
      kit.playbackState = 2;
      return never();
    },
    skipToNextItem() { kit.queue.position++; return never(); },
  };
  class AudioContext {
    sampleRate = 48000;
    destination = {};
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
  const page = vm.createContext({ MusicKit: { getInstance: () => kit }, document: { querySelector: () => audio }, AudioContext });
  page.window = page;
  const call = async (f) => JSON.parse(await vm.runInContext(`${code}\n(async () => JSON.stringify(await appleamp.${f} ?? null))()`, page));
  return { kit, call };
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
