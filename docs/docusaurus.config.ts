import {themes as prismThemes} from 'prism-react-renderer';
import type {Config} from '@docusaurus/types';
import type * as Preset from '@docusaurus/preset-classic';

const config: Config = {
  title: 'Herdr Docs',
  tagline: 'AI trading desk for independent fund managers, with an on-chain audit trail on Hedera',
  favicon: 'img/Ghost.png',

  future: {
    v4: true,
  },

  url: 'https://herdr.finance',
  baseUrl: '/docs/',

  organizationName: 'snehendu098',
  projectName: 'herdr',

  onBrokenLinks: 'throw',
  markdown: { mermaid: true },
  themes: ['@docusaurus/theme-mermaid'],

  i18n: {
    defaultLocale: 'en',
    locales: ['en'],
  },

  presets: [
    [
      'classic',
      {
        docs: {
          sidebarPath: './sidebars.ts',
          routeBasePath: '/',
        },
        blog: false,
        pages: false,
        theme: {
          customCss: './src/css/custom.css',
        },
      } satisfies Preset.Options,
    ],
  ],

  themeConfig: {
    colorMode: {
      defaultMode: 'dark',
      disableSwitch: false,
      respectPrefersColorScheme: false,
    },
    navbar: {
      title: 'Herdr Docs',
      logo: {
        alt: 'Herdr',
        src: 'img/Ghost.png',
        href: '/',
        style: { height: '28px' },
      },
      items: [
        {
          type: 'docSidebar',
          sidebarId: 'docsSidebar',
          position: 'left',
          label: 'Documentation',
        },
        {
          href: 'https://github.com/snehendu098/herdr',
          label: 'GitHub',
          position: 'right',
        },
      ],
    },
    footer: {
      style: 'dark',
      links: [
        { title: 'Start', items: [
          { label: 'Introduction', to: '/' },
          { label: 'Architecture', to: '/protocol/architecture' },
          { label: 'Running locally', to: '/development/running-locally' },
          { label: 'GitHub', href: 'https://github.com/snehendu098/herdr' },
        ]},
        { title: 'Onchain', items: [
          { label: 'FundVault', to: '/contracts/fund-vault' },
          { label: 'Pricing and NAV', to: '/mechanics/pricing-and-nav' },
          { label: 'HCS audit trail', to: '/hedera/hcs-topics' },
        ]},
        { title: 'Desk', items: [
          { label: 'AI committee', to: '/ai/committee' },
          { label: 'Risk gate', to: '/ai/risk-gate' },
        ]},
      ],
      copyright: `Copyright ${new Date().getFullYear()} Herdr. `,
    },
    prism: {
      theme: prismThemes.github,
      darkTheme: prismThemes.dracula,
      additionalLanguages: ['solidity', 'bash', 'json', 'go', 'sql'],
    },
  } satisfies Preset.ThemeConfig,
};

export default config;
