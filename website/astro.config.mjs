import starlight from '@astrojs/starlight';
import { defineConfig } from 'astro/config';

const repo = 'https://github.com/amrylil/dockotter';

export default defineConfig({
  // Needed for the sitemap, canonical links, and link previews. Set SITE_URL once there is a domain.
  site: process.env.SITE_URL || undefined,
  integrations: [
    starlight({
      title: 'Dockotter',
      logo: {
        light: './src/assets/dockotter-horizontal-color.svg',
        dark: './src/assets/dockotter-horizontal-dark.svg',
        replacesTitle: true,
      },
      locales: { root: { label: 'Bahasa Indonesia', lang: 'id' } },
      customCss: ['./src/styles/fonts.css', './src/styles/docs.css'],
      social: [{ icon: 'github', label: 'GitHub', href: repo }],
      editLink: { baseUrl: `${repo}/edit/main/website/` },
      sidebar: [
        { label: 'Mulai', items: ['docs', { autogenerate: { directory: 'docs/mulai' } }] },
        { label: 'Panduan', items: [{ autogenerate: { directory: 'docs/panduan' } }] },
        { label: 'Keamanan', items: [{ autogenerate: { directory: 'docs/keamanan' } }] },
        { label: 'Perawatan', items: [{ autogenerate: { directory: 'docs/perawatan' } }] },
        {
          label: 'Referensi',
          items: [
            { autogenerate: { directory: 'docs/referensi' } },
            { label: 'Changelog', link: `${repo}/blob/main/CHANGELOG.md` },
          ],
        },
      ],
    }),
  ],
});
