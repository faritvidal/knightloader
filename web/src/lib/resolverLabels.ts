import type { TranslationKey } from './i18n';

type Translate = (key: TranslationKey) => string;

// How a backend reads wherever it is named: the task row's badge, the volume
// chart's legend and the priority card. A product name stays as it is; a
// backend named by what it does goes through the locale files.
const PRODUCT_NAMES: Record<string, string> = {
  torbox: 'TorBox',
  alldebrid: 'AllDebrid',
  realdebrid: 'Real-Debrid',
  premiumize: 'Premiumize.me',
  debridlink: 'Debrid-Link',
  linksnappy: 'Linksnappy',
  offcloud: 'Offcloud',
  bestdebrid: 'BestDebrid',
  cocoleech: 'CocoLeech',
  cooldebrid: 'CoolDebrid',
  debriditalia: 'DebridItalia',
  deepbrid: 'Deepbrid',
  fakirdebrid: 'FakirDebrid',
  megadebrid: 'Mega-Debrid',
  multiup: 'MultiUp',
  mydebrid: 'MyDebrid',
  neodebrid: 'NeoDebrid',
  proleech: 'ProLeech',
  rpnet: 'RPNet',
  zevera: 'Zevera',
  ytdlp: 'yt-dlp',
  jd: 'JDownloader',
  mega: 'MEGA',
  '1fichier': '1fichier',
  rapidgator: 'Rapidgator',
  keep2share: 'Keep2Share',
  fileboom: 'FileBoom',
  tezfiles: 'TezFiles',
  nitroflare: 'Nitroflare',
  filer: 'filer.net',
  'rapidgator-free': 'Rapidgator',
  'keep2share-free': 'Keep2Share',
  'fileboom-free': 'FileBoom',
  'tezfiles-free': 'TezFiles',
  'filer-free': 'filer.net',
  turbobit: 'Turbobit',
  hitfile: 'Hitfile',
  gigapeta: 'GigaPeta',
  upstore: 'Upstore',
  webshare: 'Webshare',
  alfafile: 'Alfafile',
  depositfiles: 'DepositFiles',
  icerbox: 'IcerBox',
  filefactory: 'FileFactory',
  'turbobit-free': 'Turbobit',
  'hitfile-free': 'Hitfile',
  'gigapeta-free': 'GigaPeta',
  'upstore-free': 'Upstore',
  'webshare-free': 'Webshare',
  'filefactory-free': 'FileFactory',
  ddownload: 'ddownload',
  katfile: 'KatFile',
  clicknupload: 'Clicknupload',
  filespace: 'FileSpace',
  uploadrar: 'Uploadrar',
  pixeldrain: 'Pixeldrain',
  gofile: 'Gofile',
  mediafire: 'Mediafire',
  googledrive: 'Google Drive',
  dropbox: 'Dropbox',
  onedrive: 'OneDrive',
  wetransfer: 'WeTransfer',
  swisstransfer: 'SwissTransfer',
  krakenfiles: 'Krakenfiles',
  workupload: 'Workupload',
  mixdrop: 'Mixdrop',
  streamtape: 'Streamtape',
  sendspace: 'Sendspace',
  icloud: 'iCloud Drive',
  kvs: 'Kernel Video Sharing',
  sendnow: 'Send.now',
};

// The hosters on YetiShare, whose free clients go by the same name.
const YETISHARE_NAMES: Record<string, string> = {
  megaup: 'MegaUp',
  onecloudfile: '1Cloud File',
  onefilesharing: '1FileSharing',
  asdocs: 'ASDocs',
  bippupload: 'BippUpload',
  bowfile: 'BowFile',
  cnubis: 'Cnubis',
  cyberfile: 'CyberFile',
  dasan: 'DASAN',
  devdrive: 'Devdrive',
  dz4up: 'DZ4Up',
  fhscript: 'FHScript',
  fileknot: 'FileKnot',
  filestank: 'FilesTank',
  filezog: 'FileZOG',
  fireload: 'Fireload',
  gfxfile: 'GFXFile',
  iceyfile: 'IceyFile',
  imgporn: 'ImgPorn',
  iosddl: 'iOSddl',
  iwarazip: 'iwara.zip',
  koramaup: 'KoramaUp',
  loadedfiles: 'LoadedFiles',
  mediafile: 'Mediafile',
  mundofile: 'MundoFile',
  mundofileinfo: 'MundoFile.info',
  rapidshareio: 'Rapidshare.io',
  rapidstone: 'Rapid Stone',
  sbupload: 'SBUpload',
  shareplace: 'SharePlace',
  sqzfile: 'SQZFILE',
  syncsonline: 'Syncs Online',
  truefile: 'TrueFile',
  udrop: 'udrop',
  ultimbox: 'UltimBox',
  xenupload: 'Xenupload',
};
for (const [id, name] of Object.entries(YETISHARE_NAMES)) {
  PRODUCT_NAMES[id] = name;
  PRODUCT_NAMES[`${id}-free`] = name;
}

const DESCRIBED: Record<string, TranslationKey> = {
  direct: 'resolver.direct',
  http: 'resolver.http',
  torrent: 'resolver.torrent',
  nntp: 'resolver.nntp',
};

/** resolverLabel names a backend, or returns the id itself when it is unknown,
 *  so a legend entry is never blank. */
export function resolverLabel(id: string, t: Translate): string {
  const key = DESCRIBED[id];
  return key ? t(key) : (PRODUCT_NAMES[id] ?? id);
}

// The debrid services of the accounts catalogue (internal/accounts), by the
// site whose mark stands for them: bundled in public/hosters where there is
// one, else fetched by the instance.
export const DEBRID_SITES: Readonly<Record<string, string>> = {
  torbox: 'torbox.app',
  alldebrid: 'alldebrid.com',
  realdebrid: 'real-debrid.com',
  debridlink: 'debrid-link.com',
  premiumize: 'premiumize.me',
  linksnappy: 'linksnappy.com',
  offcloud: 'offcloud.com',
  bestdebrid: 'bestdebrid.com',
  cocoleech: 'cocoleech.com',
  cooldebrid: 'cooldebrid.com',
  debriditalia: 'debriditalia.com',
  deepbrid: 'deepbrid.com',
  fakirdebrid: 'fakirdebrid.net',
  megadebrid: 'mega-debrid.eu',
  multiup: 'multiup.io',
  mydebrid: 'mydebrid.com',
  neodebrid: 'neodebrid.com',
  proleech: 'proleech.link',
  rpnet: 'rpnet.biz',
  zevera: 'zevera.com',
};
