use ratatui::style::Color;

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum ThemeKind {
    Dark,
    Dracula,
    Nord,
    Gruvbox,
    Monokai,
    OneDark,
    Ember,
    Light,
}

impl ThemeKind {
    pub const ALL: [ThemeKind; 8] = [
        ThemeKind::Dark,
        ThemeKind::Dracula,
        ThemeKind::Nord,
        ThemeKind::Gruvbox,
        ThemeKind::Monokai,
        ThemeKind::OneDark,
        ThemeKind::Ember,
        ThemeKind::Light,
    ];

    pub fn from_name(name: &str) -> Self {
        match name.trim().to_ascii_lowercase().as_str() {
            "dracula" => Self::Dracula,
            "nord" => Self::Nord,
            "gruvbox" => Self::Gruvbox,
            "monokai" => Self::Monokai,
            "one-dark" | "onedark" => Self::OneDark,
            "ember" => Self::Ember,
            "light" => Self::Light,
            _ => Self::Dark,
        }
    }

    pub fn as_str(&self) -> &'static str {
        match self {
            Self::Dark => "dark",
            Self::Dracula => "dracula",
            Self::Nord => "nord",
            Self::Gruvbox => "gruvbox",
            Self::Monokai => "monokai",
            Self::OneDark => "one-dark",
            Self::Ember => "ember",
            Self::Light => "light",
        }
    }

    pub fn label(&self) -> &'static str {
        match self {
            Self::Dark => "Tokyo Night",
            Self::Dracula => "Dracula",
            Self::Nord => "Nord",
            Self::Gruvbox => "Gruvbox",
            Self::Monokai => "Monokai",
            Self::OneDark => "One Dark",
            Self::Ember => "Ember",
            Self::Light => "Light",
        }
    }

    pub fn next(&self) -> Self {
        let idx = Self::ALL.iter().position(|t| t == self).unwrap_or(0);
        Self::ALL[(idx + 1) % Self::ALL.len()]
    }

    pub fn palette(&self) -> ThemePalette {
        match self {
            Self::Dark => ThemePalette {
                bg: rgb(0x1a, 0x1b, 0x26),
                surface: rgb(0x24, 0x28, 0x3b),
                raised: rgb(0x29, 0x2e, 0x42),
                fg: rgb(0xa9, 0xb1, 0xd6),
                highlight: rgb(0x7a, 0xa2, 0xf7),
                selected: rgb(0x36, 0x4a, 0x82),
                accent: rgb(0xbb, 0x9a, 0xf7),
                mono: rgb(0xd7, 0xd7, 0xd7),
                stack: rgb(0xf5, 0xc5, 0x42),
                success: rgb(0x9e, 0xce, 0x6a),
                error: rgb(0xf7, 0x76, 0x8e),
                warning: rgb(0xe0, 0xaf, 0x68),
                subtle: rgb(0x56, 0x5f, 0x89),
                border: rgb(0x41, 0x48, 0x68),
                cyan: rgb(0x7d, 0xcf, 0xff),
            },
            Self::Dracula => ThemePalette {
                bg: rgb(0x28, 0x2a, 0x36),
                surface: rgb(0x34, 0x37, 0x46),
                raised: rgb(0x44, 0x47, 0x5a),
                fg: rgb(0xf8, 0xf8, 0xf2),
                highlight: rgb(0xbd, 0x93, 0xf9),
                selected: rgb(0x44, 0x47, 0x5a),
                accent: rgb(0xff, 0x79, 0xc6),
                mono: rgb(0xf8, 0xf8, 0xf2),
                stack: rgb(0xf1, 0xfa, 0x8c),
                success: rgb(0x50, 0xfa, 0x7b),
                error: rgb(0xff, 0x55, 0x55),
                warning: rgb(0xf1, 0xfa, 0x8c),
                subtle: rgb(0x62, 0x72, 0xa4),
                border: rgb(0x44, 0x47, 0x5a),
                cyan: rgb(0x8b, 0xe9, 0xfd),
            },
            Self::Nord => ThemePalette {
                bg: rgb(0x2e, 0x34, 0x40),
                surface: rgb(0x3b, 0x42, 0x52),
                raised: rgb(0x43, 0x4c, 0x5e),
                fg: rgb(0xd8, 0xde, 0xe9),
                highlight: rgb(0x88, 0xc0, 0xd0),
                selected: rgb(0x43, 0x4c, 0x5e),
                accent: rgb(0xb4, 0x8e, 0xad),
                mono: rgb(0xe5, 0xe9, 0xf0),
                stack: rgb(0xeb, 0xcb, 0x8b),
                success: rgb(0xa3, 0xbe, 0x8c),
                error: rgb(0xbf, 0x61, 0x6a),
                warning: rgb(0xeb, 0xcb, 0x8b),
                subtle: rgb(0x4c, 0x56, 0x6a),
                border: rgb(0x43, 0x4c, 0x5e),
                cyan: rgb(0x8f, 0xbc, 0xbb),
            },
            Self::Gruvbox => ThemePalette {
                bg: rgb(0x28, 0x28, 0x28),
                surface: rgb(0x3c, 0x38, 0x36),
                raised: rgb(0x50, 0x49, 0x45),
                fg: rgb(0xeb, 0xdb, 0xb2),
                highlight: rgb(0xfe, 0x80, 0x19),
                selected: rgb(0x50, 0x49, 0x45),
                accent: rgb(0xb8, 0xbb, 0x26),
                mono: rgb(0xeb, 0xdb, 0xb2),
                stack: rgb(0xfa, 0xbd, 0x2f),
                success: rgb(0xb8, 0xbb, 0x26),
                error: rgb(0xfb, 0x49, 0x34),
                warning: rgb(0xfa, 0xbd, 0x2f),
                subtle: rgb(0x92, 0x83, 0x74),
                border: rgb(0x50, 0x49, 0x45),
                cyan: rgb(0x8e, 0xc0, 0x7c),
            },
            Self::Monokai => ThemePalette {
                bg: rgb(0x27, 0x28, 0x22),
                surface: rgb(0x38, 0x3a, 0x30),
                raised: rgb(0x49, 0x48, 0x3e),
                fg: rgb(0xf8, 0xf8, 0xf2),
                highlight: rgb(0xa6, 0xe2, 0x2e),
                selected: rgb(0x49, 0x48, 0x3e),
                accent: rgb(0xf9, 0x26, 0x72),
                mono: rgb(0xf8, 0xf8, 0xf2),
                stack: rgb(0xe6, 0xdb, 0x74),
                success: rgb(0xa6, 0xe2, 0x2e),
                error: rgb(0xf9, 0x26, 0x72),
                warning: rgb(0xe6, 0xdb, 0x74),
                subtle: rgb(0x75, 0x71, 0x5e),
                border: rgb(0x49, 0x48, 0x3e),
                cyan: rgb(0x66, 0xd9, 0xef),
            },
            Self::OneDark => ThemePalette {
                bg: rgb(0x28, 0x2c, 0x34),
                surface: rgb(0x32, 0x38, 0x42),
                raised: rgb(0x3e, 0x44, 0x52),
                fg: rgb(0xab, 0xb2, 0xbf),
                highlight: rgb(0x61, 0xaf, 0xef),
                selected: rgb(0x3e, 0x44, 0x52),
                accent: rgb(0xc6, 0x78, 0xdd),
                mono: rgb(0xab, 0xb2, 0xbf),
                stack: rgb(0xe2, 0xc0, 0x8d),
                success: rgb(0x98, 0xc3, 0x79),
                error: rgb(0xe0, 0x6c, 0x75),
                warning: rgb(0xd1, 0x9a, 0x66),
                subtle: rgb(0x5c, 0x63, 0x70),
                border: rgb(0x3e, 0x44, 0x52),
                cyan: rgb(0x56, 0xb6, 0xc2),
            },
            Self::Ember => ThemePalette {
                bg: rgb(0x1c, 0x17, 0x18),
                surface: rgb(0x25, 0x1e, 0x20),
                raised: rgb(0x32, 0x27, 0x2a),
                fg: rgb(0xf2, 0xe9, 0xe3),
                highlight: rgb(0xff, 0xb8, 0x6b),
                selected: rgb(0x4a, 0x36, 0x30),
                accent: rgb(0xf3, 0xa6, 0xd7),
                mono: rgb(0xff, 0xf8, 0xf0),
                stack: rgb(0xf6, 0xc1, 0x77),
                success: rgb(0x9c, 0xcf, 0x8a),
                error: rgb(0xec, 0x6a, 0x7a),
                warning: rgb(0xf6, 0xc1, 0x77),
                subtle: rgb(0xc2, 0xaa, 0xa5),
                border: rgb(0x65, 0x4c, 0x4a),
                cyan: rgb(0x79, 0xd8, 0xd0),
            },
            Self::Light => ThemePalette {
                bg: rgb(0xf5, 0xf7, 0xfb),
                surface: rgb(0xed, 0xf1, 0xf7),
                raised: rgb(0xff, 0xff, 0xff),
                fg: rgb(0x1d, 0x27, 0x35),
                highlight: rgb(0x14, 0x7c, 0xb8),
                selected: rgb(0xdb, 0xee, 0xff),
                accent: rgb(0x75, 0x46, 0xb9),
                mono: rgb(0x11, 0x18, 0x27),
                stack: rgb(0xa8, 0x60, 0x00),
                success: rgb(0x23, 0x7a, 0x47),
                error: rgb(0xc9, 0x3d, 0x4d),
                warning: rgb(0xa8, 0x60, 0x00),
                subtle: rgb(0x5c, 0x6c, 0x82),
                border: rgb(0xc5, 0xd0, 0xdf),
                cyan: rgb(0x14, 0x7c, 0xb8),
            },
        }
    }
}

#[derive(Debug, Clone, Copy)]
pub struct ThemePalette {
    pub bg: Color,
    pub surface: Color,
    pub raised: Color,
    pub fg: Color,
    pub highlight: Color,
    pub selected: Color,
    pub accent: Color,
    pub mono: Color,
    pub stack: Color,
    pub success: Color,
    pub error: Color,
    pub warning: Color,
    pub subtle: Color,
    pub border: Color,
    pub cyan: Color,
}

const fn rgb(r: u8, g: u8, b: u8) -> Color {
    Color::Rgb(r, g, b)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn theme_cycles_through_all_variants() {
        let mut current = ThemeKind::Dark;
        for _ in 0..ThemeKind::ALL.len() {
            current = current.next();
        }
        assert_eq!(current, ThemeKind::Dark);
    }

    #[test]
    fn normalizes_tokyo_night_to_dark() {
        assert_eq!(ThemeKind::from_name("tokyo-night"), ThemeKind::Dark);
        assert_eq!(ThemeKind::from_name("nord"), ThemeKind::Nord);
        assert_eq!(ThemeKind::from_name("unknown"), ThemeKind::Dark);
    }
}
