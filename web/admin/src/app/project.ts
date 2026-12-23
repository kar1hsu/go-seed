import packageJson from '../../package.json'

// Only the public project identifier crosses the build boundary.
const deployment = import.meta.env.VITE_PROJECT_NAME
const custom =
  deployment && deployment !== 'goseed' && deployment !== 'goseed-mini'

export const project = {
  name: custom ? deployment : 'GoSeed',
  logo: `${import.meta.env.BASE_URL}seed.svg`,
  version: packageJson.version,
  repository: custom ? '' : 'https://github.com/kar1hsu/go-seed',
  dependencies: packageJson.dependencies,
}
