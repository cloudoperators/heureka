// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package scanner_run

import (
	"context"

	"github.com/cloudoperators/heureka/internal/app/common"
	"github.com/cloudoperators/heureka/internal/app/event"
	"github.com/cloudoperators/heureka/internal/database"
	"github.com/cloudoperators/heureka/internal/entity"
	appErrors "github.com/cloudoperators/heureka/internal/errors"
	"github.com/sirupsen/logrus"
)

type scannerRunHandler struct {
	database      database.Database
	eventRegistry event.EventRegistry
	keepNRuns     int
}

const maxRetentionValue = 2000

func NewScannerRunHandler(handlerContext common.HandlerContext, keepNRuns uint64) ScannerRunHandler {
	if keepNRuns > maxRetentionValue {
		logrus.Warningf("Limiting max number of retentions from %d to %d", keepNRuns, maxRetentionValue)
		keepNRuns = uint64(maxRetentionValue)
	}

	return &scannerRunHandler{
		database:      handlerContext.DB,
		eventRegistry: handlerContext.EventReg,
		keepNRuns:     int(keepNRuns),
	}
}

func (srh *scannerRunHandler) CreateScannerRun(sr *entity.ScannerRun) (bool, error) {
	_, err := srh.database.CreateScannerRun(sr)
	if err != nil {
		return false, appErrors.E(appErrors.CallerOp(), "ScannerRun", appErrors.Internal, "error creating scanner run", err)
	}

	srh.eventRegistry.PushEvent(&CreateScannerRunEvent{sr})

	return true, nil
}

func (srh *scannerRunHandler) CompleteScannerRun(uuid string) (bool, error) {
	op := appErrors.CallerOp()

	_, err := srh.database.CompleteScannerRun(uuid)
	if err != nil {
		return false, appErrors.E(op, "ScannerRun", appErrors.Internal, "error updating scanner run", err)
	}

	if _, err := srh.database.Autopatch(context.Background()); err != nil {
		return false, appErrors.E(op, "ScannerRun", appErrors.Internal, "error executing autopatch", err)
	}

	if err := srh.database.Autoclean(context.Background(), srh.keepNRuns); err != nil {
		return false, appErrors.E(op, "ScannerRun", appErrors.Internal, "error executing autoclean", err)
	}

	srh.eventRegistry.PushEvent(&UpdateScannerRunEvent{successfulRun: true})

	return true, nil
}

func (srh *scannerRunHandler) FailScannerRun(uuid string, message string) (bool, error) {
	_, err := srh.database.FailScannerRun(uuid, message)
	if err != nil {
		return false, appErrors.E(appErrors.CallerOp(), "ScannerRun", appErrors.Internal, "error updating scanner run", err)
	}

	srh.eventRegistry.PushEvent(&UpdateScannerRunEvent{successfulRun: false})

	return true, nil
}

func (srh *scannerRunHandler) GetScannerRunTags() ([]string, error) {
	var res []string

	res, err := srh.database.GetScannerRunTags()
	if err != nil {
		return nil, err
	}

	return res, nil
}

func (srh *scannerRunHandler) GetScannerRuns(
	filter *entity.ScannerRunFilter,
	listOptions *entity.ListOptions,
) ([]entity.ScannerRun, error) {
	var res []entity.ScannerRun

	res, err := srh.database.GetScannerRuns(filter)
	if err != nil {
		return nil, err
	}

	return res, nil
}

func (srh *scannerRunHandler) CountScannerRuns(filter *entity.ScannerRunFilter) (int, error) {
	var res int

	res, err := srh.database.CountScannerRuns(filter)
	if err != nil {
		return -1, err
	}

	return res, nil
}
