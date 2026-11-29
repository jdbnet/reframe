// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !server

package db

import (
	"fmt"

	"gorm.io/gorm"
)

func openMySQL(string) (*gorm.DB, error) {
	return nil, fmt.Errorf("mariadb is not available in the desktop build")
}
