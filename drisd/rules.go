package main

import "time"

var rules = map[string]Rule{
	"DATAOWNER": {
		Key: []string{
			"DataOwnerCode",
		},
		Duration: 720 * time.Hour,
	},
	"DESTINATION": {
		Key: []string{
			"DataOwnerCode",
			"DestinationCode",
		},
		Duration: 168 * time.Hour,
	},
	"LINE": {
		Key: []string{
			"DataOwnerCode",
			"LinePlanningNumber",
		},
		Duration: 168 * time.Hour,
	},
	"LOCALSERVICEGROUPPASSTIME": {
		Key: []string{
			"DataOwnerCode",
			"UserStopCode",
			"LocalServiceLevelCode",
			"LinePlanningNumber",
			"VehicleJourneyNumber",
			"FortifyOrderNumber",
			"UserStopOrderNumber",
		},
		Duration: 168 * time.Hour,
	},
	"LOCALSERVICEGROUP": {
		Key: []string{
			"DataOwnerCode",
			"LocalServiceLevelCode",
		},
		Duration: 168 * time.Hour,
	},
	"LOCALSERVICEGROUPVALIDITY": {
		Key: []string{
			"DataOwnerCode",
			"LocalServiceLevelCode",
			"OperationDate",
		},
		Duration: 168 * time.Hour,
	},
	"DATEDPASSTIME": {
		Key: []string{
			"DataOwnerCode",
			"TimingPointCode",
			"OperationDate",
			"LinePlanningNumber",
			"JourneyNumber",
			"FortifyOrderNumber",
			"UserStopOrderNumber",
		},
		Timestamp: "LastUpdateTimeStamp",
		Duration:  15 * time.Minute,
	},
	"GENERALMESSAGEUPDATE": {
		Key: []string{
			"DataOwnerCode",
			"TimingPointCode",
			"MessageCodeDate",
			"MessageCodeNumber",
			"TimingPointDataOwnerCode",
			"MessageType",
		},
		Timestamp: "MessageTimeStamp",
		Duration:  48 * time.Hour,
	},
	"GENERALMESSAGEDELETE": {
		Key: []string{
			"DataOwnerCode",
			"TimingPointCode",
			"MessageCodeDate",
			"MessageCodeNumber",
			"TimingPointDataOwnerCode",
		},
		Duration: 48 * time.Hour,
	},
}
