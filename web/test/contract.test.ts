/**
 * 跨语言共享的解析向量：TypeScript（web/）与 Go（internal/steam）读**同一份**文件。
 *
 * ★ 口径改了一边没改另一边 → 门禁立刻变红。
 *   文件在仓库根的 contracts/steam-cases.json。
 */

import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

import { atPath, parseVDF } from '../src/steam/vdf.ts';
import {
  parseLibraryFolders,
  parseLocalConfig,
  parseLoginUsers,
  parseManifest,
} from '../src/steam/library.ts';

const here = dirname(fileURLToPath(import.meta.url));
const contractPath = resolve(here, '..', '..', 'contracts', 'steam-cases.json');
const cases = JSON.parse(readFileSync(contractPath, 'utf8')) as {
  vdfParse: {
    name: string;
    input: string;
    expect: {
      topLevelKeys: string[];
      path?: string;
      value?: string;
      childCount?: Record<string, number>;
      leafValue?: Record<string, string>;
    };
  }[];
  libraryFolders: {
    name: string;
    input: string;
    expect: { folders: { path: string; apps: number[] }[] };
  }[];
  loginUsers: {
    name: string;
    input: string;
    expect: {
      users: {
        steamId64: string;
        accountName: string;
        personaName: string;
        mostRecent: boolean;
        accountId32: string;
      }[];
    };
  }[];
  localConfig: {
    name: string;
    input: string;
    expect: {
      apps: Record<
        string,
        { playtimeMinutes: number | null; lastPlayedUnix: number | null }
      >;
    };
  }[];
  appManifest: {
    name: string;
    input: string;
    expect: {
      appId: number;
      name: string;
      installDir: string;
      sizeOnDisk: number;
      lastPlayedUnix: number | null;
    };
  }[];
};

test('共享向量：VDF 解析', () => {
  assert.ok(cases.vdfParse.length > 0, '共享向量里没有 vdfParse 用例');
  for (const tc of cases.vdfParse) {
    const root = parseVDF(tc.input);
    assert.equal(root.children.length, tc.expect.topLevelKeys.length, tc.name);
    tc.expect.topLevelKeys.forEach((k, i) => {
      assert.equal(root.children[i]?.key, k, `${tc.name} 顶层键[${i}]`);
    });
    if (tc.expect.path) {
      const node = atPath(root, tc.expect.path);
      assert.ok(node, `${tc.name} 路径 ${tc.expect.path} 不存在`);
      assert.equal(node.value, tc.expect.value ?? '', `${tc.name} ${tc.expect.path}`);
    }
    for (const [path, want] of Object.entries(tc.expect.childCount ?? {})) {
      const node = atPath(root, path);
      assert.ok(node, `${tc.name} 路径 ${path} 不存在`);
      assert.equal(node.children.length, want, `${tc.name} ${path} 子节点数`);
    }
    for (const [path, want] of Object.entries(tc.expect.leafValue ?? {})) {
      const node = atPath(root, path);
      assert.ok(node, `${tc.name} 路径 ${path} 不存在`);
      assert.equal(node.value, want, `${tc.name} ${path}`);
    }
  }
});

test('共享向量：libraryfolders', () => {
  for (const tc of cases.libraryFolders) {
    const got = parseLibraryFolders(tc.input);
    assert.equal(got.length, tc.expect.folders.length, tc.name);
    tc.expect.folders.forEach((want, i) => {
      assert.equal(got[i]?.path, want.path, `${tc.name} 库路径`);
      assert.deepEqual(got[i]?.apps, want.apps, `${tc.name} 库 appid`);
    });
  }
});

test('共享向量：loginusers', () => {
  for (const tc of cases.loginUsers) {
    const got = parseLoginUsers(tc.input);
    assert.equal(got.length, tc.expect.users.length, tc.name);
    tc.expect.users.forEach((want, i) => {
      const g = got[i];
      assert.ok(g, tc.name);
      assert.equal(g.steamId64, want.steamId64, `${tc.name} steamId64`);
      assert.equal(g.accountName, want.accountName, `${tc.name} accountName`);
      assert.equal(g.personaName, want.personaName, `${tc.name} personaName`);
      assert.equal(g.mostRecent, want.mostRecent, `${tc.name} mostRecent`);
      assert.equal(g.accountId32, want.accountId32, `${tc.name} accountId32`);
    });
  }
});

test('共享向量：localconfig（未知时长必须是 null）', () => {
  for (const tc of cases.localConfig) {
    const got = parseLocalConfig(tc.input);
    assert.equal(Object.keys(got).length, Object.keys(tc.expect.apps).length, tc.name);
    for (const [appid, want] of Object.entries(tc.expect.apps)) {
      const entry = got[appid];
      assert.ok(entry, `${tc.name} 缺 appid ${appid}`);
      // ★ 未知时长必须是 null（未知 ≠ 0）—— 与 Go 侧同一条纪律。
      assert.equal(
        entry.playtimeMinutes === null,
        want.playtimeMinutes === null,
        `${tc.name} appid ${appid} 时长的 nil 性`,
      );
      if (want.playtimeMinutes !== null) {
        assert.equal(entry.playtimeMinutes, want.playtimeMinutes, `${tc.name} appid ${appid} 时长`);
      }
      assert.equal(
        entry.lastPlayedUnix === null,
        want.lastPlayedUnix === null,
        `${tc.name} appid ${appid} 最后游玩的 nil 性`,
      );
      if (want.lastPlayedUnix !== null) {
        assert.equal(entry.lastPlayedUnix, want.lastPlayedUnix, `${tc.name} appid ${appid} 最后游玩`);
      }
    }
  }
});

test('共享向量：appmanifest', () => {
  for (const tc of cases.appManifest) {
    const got = parseManifest(tc.input);
    const w = tc.expect;
    assert.equal(got.appId, w.appId, `${tc.name} appId`);
    assert.equal(got.name, w.name, `${tc.name} name`);
    assert.equal(got.installDir, w.installDir, `${tc.name} installDir`);
    assert.equal(got.sizeOnDisk, w.sizeOnDisk, `${tc.name} sizeOnDisk`);
    assert.equal(got.lastPlayedUnix === null, w.lastPlayedUnix === null, `${tc.name} 最后游玩的 nil 性`);
    if (w.lastPlayedUnix !== null) {
      assert.equal(got.lastPlayedUnix, w.lastPlayedUnix, `${tc.name} 最后游玩`);
    }
  }
});

test('共享向量文件本身存在且非空', () => {
  assert.ok(contractPath.endsWith(join('contracts', 'steam-cases.json')));
  assert.ok(readFileSync(contractPath, 'utf8').length > 100);
});
