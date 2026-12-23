import packageJson from '../../package.json'

// Only public project and build metadata reach the browser.
const deployment = import.meta.env.VITE_PROJECT_NAME
const custom =
  deployment && deployment !== 'goseed' && deployment !== 'goseed-mini'

export const project = {
  name: custom ? deployment : 'GoSeed',
  logo: `${import.meta.env.BASE_URL}seed.svg`,
  version: packageJson.version,
  revision: import.meta.env.VITE_BUILD_REVISION || 'local',
  builtAt: import.meta.env.VITE_BUILD_TIME,
  repository: custom ? '' : 'https://github.com/kar1hsu/go-seed',
  dependencies: packageJson.dependencies,
}
