// Metro for this example: @lanthra/react-native is linked from the repository (file:), so Metro
// watches its folder and resolves React only from this app, never the repository's second copy.
const path = require('node:path');
const { getDefaultConfig } = require('expo/metro-config');

const config = getDefaultConfig(__dirname);
config.watchFolders = [path.resolve(__dirname, '../../../packages/js/react-native')];
config.resolver.nodeModulesPaths = [path.resolve(__dirname, 'node_modules')];
config.resolver.disableHierarchicalLookup = true;
module.exports = config;
