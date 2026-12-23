import packageJson from '../../package.json'

export const project = {
  name: 'GoSeed',
  logo: `${import.meta.env.BASE_URL}seed.svg`,
  version: packageJson.version,
  repository: 'https://github.com/kar1hsu/go-seed',
  dependencies: packageJson.dependencies,
}
