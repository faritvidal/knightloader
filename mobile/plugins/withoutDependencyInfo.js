const { withAppBuildGradle } = require('expo/config-plugins');

/**
 * Leaves the dependency metadata block out of the APK. F-Droid ships our signed
 * APK and refuses one that carries it, since only Google can read it. The
 * bundle for Play keeps it.
 */
module.exports = function withoutDependencyInfo(config) {
  return withAppBuildGradle(config, (cfg) => {
    const anchor = /^android \{\n/m;
    if (!anchor.test(cfg.modResults.contents)) {
      throw new Error('withoutDependencyInfo: no android block in app/build.gradle, the Expo template changed.');
    }
    cfg.modResults.contents = cfg.modResults.contents.replace(
      anchor,
      'android {\n    dependenciesInfo {\n        includeInApk = false\n    }\n',
    );
    return cfg;
  });
};
