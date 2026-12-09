<?php

// static-php-cli runs this script at each point in its build, through
// `spc build --with-added-patch`. scripts/build-php-artifacts.sh passes it.

declare(strict_types=1);

// static-php-cli loads this script again at every point, so define the helper
// only once.
if (!function_exists('routa_replace_once')) {
    // routa_replace_once swaps $search for $replace in $file, once. It does
    // nothing when the file already holds $replace, and fails when $search is
    // missing, so a source change upstream stops the build instead of being
    // skipped.
    function routa_replace_once(string $file, string $search, string $replace): void
    {
        $text = file_get_contents($file);
        if ($text === false) {
            throw new RuntimeException("cannot read {$file}");
        }
        if (str_contains($text, $replace)) {
            return;
        }
        $patched = str_replace($search, $replace, $text, $count);
        if ($count !== 1) {
            throw new RuntimeException("{$file} does not contain the text routa patches: {$search}");
        }
        file_put_contents($file, $patched);
    }
}

// SQLite 3.48 and newer build with autosetup instead of autoconf.
if (patch_point() === 'before-library[sqlite]-build') {
    $sqlite = SOURCE_PATH . '/sqlite';
    // autosetup stops at options it does not know, and static-php-cli passes
    // --with-pic and --enable-pic to every library.
    routa_replace_once(
        "{$sqlite}/configure",
        '"$dir/autosetup" "$@"',
        '"$dir/autosetup" --disable-option-checking "$@"',
    );
    // static-php-cli puts -lm, -lpthread and -ldl in LIBS. With those there,
    // configure finds the math, thread and dlopen functions without adding
    // the flags itself, but its Makefile ignores LIBS, so the sqlite3 shell
    // fails to link. Without LIBS, configure adds the flags the system needs.
    routa_replace_once(
        "{$sqlite}/configure",
        'export WRAPPER;',
        'export WRAPPER; unset LIBS;',
    );
}
